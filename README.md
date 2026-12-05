# Meadow Go SDK

The Go SDK for the [Meadow](https://docs.usemeadow.ai) API: sandboxes, snapshots, volumes, images, sandbox providers, projects, keys, provider keys, agent sign-ins, usage, budgets, the audit log, and the people of an account. It has a method for every operation of the API outside the model routes.

Preview, version 0.3.0. The API it calls is in private beta. The full API reference is at [docs.usemeadow.ai](https://docs.usemeadow.ai), and the Go reference for this module is on [pkg.go.dev](https://pkg.go.dev/github.com/polymath-ai-labs/meadow-go).

Model calls are not in this SDK. Meadow serves the OpenAI Chat Completions, OpenAI Responses and Anthropic Messages formats, so keep the official OpenAI and Anthropic Go SDKs for those and pass your Meadow key (see [Model calls](#model-calls)).

## Install

Needs Go 1.26 or newer.

```bash
go get github.com/polymath-ai-labs/meadow-go@v0.3.0
```

## Set your key

```bash
export MEADOW_API_KEY="mdw_..."
```

`meadow.NewClient` trims spaces, tabs and line breaks from both ends of the key, so a key read from a file works as it is. A key of only whitespace counts as none (`meadow.ErrNoAPIKey`), and a key with a line break or a NUL character inside is an error whose text never holds the key.

`MEADOW_BASE_URL` is optional. Without it the client calls `https://api.usemeadow.ai`. `meadow.WithAPIKey` and `meadow.WithBaseURL` set both in code. The people operations take a signed-in person's session token instead: see [People and sign-in](#people-and-sign-in).

The project needs a stored key for a sandbox provider (Daytona, Modal or E2B) before it can create a sandbox. See the Quickstart in the [Meadow docs](https://docs.usemeadow.ai), step 2.

## Quickstart

Create a sandbox, run a command, copy a file in and out, then delete the sandbox. In a new folder:

```bash
go mod init example.com/hello
go get github.com/polymath-ai-labs/meadow-go
```

Save this as `main.go` and run `go run .`:

```go
// Command quickstart creates a sandbox, runs a command in it, copies a file
// in and out, then deletes the sandbox.
package main

import (
	"context"
	"fmt"
	"io"
	"log"

	"github.com/polymath-ai-labs/meadow-go"
)

func main() {
	if err := run(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	// Reads MEADOW_API_KEY, and MEADOW_BASE_URL when it is set.
	client, err := meadow.NewClient()
	if err != nil {
		return err
	}

	sandbox, err := client.Sandboxes.Create(ctx, meadow.SandboxCreate{
		Name:  meadow.Ptr("my-first-sandbox"),
		Image: meadow.Ptr("python:3.12-slim"),
		// The smallest size: 1 CPU and 1024 MB. The default is 2 CPU and 4096 MB.
		Resources:      &meadow.Resources{CPU: meadow.Ptr(1.0), MemoryMb: meadow.Ptr(1024)},
		TimeoutSeconds: meadow.Ptr(600),
	}, &meadow.CreateSandboxParams{Wait: meadow.Ptr(true)})
	if err != nil {
		return err
	}
	defer sandbox.Close() // deletes the sandbox
	if sandbox.Status != meadow.SandboxStatusRunning {
		return fmt.Errorf("sandbox %s is %s", sandbox.ID, sandbox.Status)
	}
	fmt.Println("sandbox", sandbox.ID, "is running")

	result, err := sandbox.Exec(ctx, meadow.ExecRequest{
		Command: meadow.Shell("python --version && echo hello from the sandbox"),
	})
	if err != nil {
		return err
	}
	fmt.Print("exit code ", result.ExitCode, "\n", result.Stdout)

	if err := sandbox.UploadFile(ctx, "/tmp/greeting.txt", []byte("hello from my machine\n")); err != nil {
		return err
	}
	file, err := sandbox.DownloadFile(ctx, "/tmp/greeting.txt")
	if err != nil {
		return err
	}
	defer file.Close()
	content, err := io.ReadAll(file)
	if err != nil {
		return err
	}
	fmt.Print("downloaded: ", string(content))
	return nil
}
```

```text
sandbox sbx_... is running
exit code 0
Python 3.12.13
hello from the sandbox
downloaded: hello from my machine
```

`defer sandbox.Close()` deletes the sandbox when `run` returns, on an error too. `TimeoutSeconds` ends it after ten minutes if your program dies first.

## Usage

The client has one field per group of operations:

| Field | Methods |
| --- | --- |
| `Sandboxes` | `Create`, `CreateBatch`, `Get`, `List`, `PreviewRoute`, `Update`, `Delete`, `Exec`, `ExecStream`, `ExecBackground`, `GetExec`, `KillExec`, `WriteStdin`, `GetPortAccess`, `CreateSSHAccess`, `UploadFile`, `DownloadFile`, `DownloadFileBytes`, `WaitRunning`, `Pause`, `Resume`, `Snapshot`, `GetDesktopScreen`, `GetDesktopScreenRegion`, `SendDesktopInput`, `GetDesktopStream`, `PublishPort`, `UnpublishPort`, `ListExecPorts` |
| `Files` | `Read`, `Write`, `Upload`, `UploadTar`, `Download`, `DownloadTar`, `List`, `Stat`, `Mkdir`, `Move`, `Copy`, `Delete`, `Chmod`, `SetPermissions`, `Symlink`, `Search`, `SearchContents`, `Find`, `Replace`, `ReadMany`, `WriteMany`, `SignLink`, `RevokeLinks`, `Watch` |
| `Models` | `List`, `Get`, `ListGemini`, `GetGemini` |
| `Snapshots` | `List`, `Get`, `Delete`, `WaitReady` |
| `Volumes` | `Create`, `List`, `Get`, `Delete` |
| `Providers` | `List`, `Get` |
| `Images` | `Create` (from a Dockerfile), `Register` (an image you already have at a provider), `Get`, `List`, `Delete`, `CreateBuildContext` |
| `Projects` | `Create`, `Get`, `List`, `Update`, `Delete`, `ListMembers`, `AddMember`, `RemoveMember` |
| `Keys` | `Create`, `Get`, `GetCurrent`, `List`, `Update`, `Rotate`, `Revoke` |
| `ProviderKeys` | `List`, `Set`, `Delete`, `Verify` for a provider's first key, `SetKey`, `UpdateKey`, `DeleteKey`, `VerifyKey` for a named key, `Reorder`, `ListModalEnvironments` |
| `AgentCredentials` | `List`, `Put`, `Delete` |
| `Usage` | `Get`, `ListRequests`, `GetGeneration`, `GetPricing`, `GetRetention` |
| `Budgets` | `Get`, `Set`, `Delete` for the account, `GetProject`, `SetProject`, `DeleteProject` for a project |
| `AuditLogs` | `List` |
| `Members` | `List`, `Update`, `Remove` (session token only) |
| `Invites` | `List`, `Create`, `Revoke`, `Resend`, `Accept` (session token only), `GetLink` (no key) |
| `Me` | `Get`, `GetPreferences`, `SetPreferences` (session token only) |
| `AccessRequests` | `Create` (no key) |

A `*meadow.Sandbox` has the same file and port operations without the sandbox id: `sandbox.Files.Read(ctx, path)` and `sandbox.Ports.Publish(ctx, 8080, body)`.

Some operations are behind feature flags that are off by default. They may be off for your account: then the call returns a `*meadow.FeatureDisabledError` (see [Errors](#errors)). The doc comment of each such method names its flag.

The method names are the same in the Go, Python and Node SDKs, in each language's casing: `client.Sandboxes.CreateSSHAccess` here is `client.sandboxes.create_ssh_access` in Python and `client.sandboxes.createSSHAccess` in Node.

`Sandboxes.PreviewRoute` takes the body of a create and returns the providers that create would try, in order, and the ones it would leave out, with the reason. It creates nothing and calls no provider.

`Sandboxes.WaitRunning` and `sandbox.WaitRunning` poll until the sandbox runs. They wait at most 5 minutes and poll every second, as the Python and Node SDKs do; `&meadow.WaitRunningParams{Timeout: ..., Interval: ...}` changes both, and a deadline on the context ends the wait sooner. A sandbox that fails returns a `*meadow.SandboxFailedError` (see [Errors](#errors)). A status the SDK does not know counts as not running yet, so the wait goes on until the timeout; it never returns success for one.

The request and response types, such as `meadow.SandboxCreate` and `meadow.SandboxObject`, are generated from `openapi.yaml`. Optional fields are pointers: `meadow.Ptr(v)` makes one.

### Updates send only what you set

An optional field that the API also accepts as `null` is a `meadow.Nullable[T]`. It has three states. Its zero value is left out of the request, so the server keeps the field. `meadow.Null[T]()` sends `null`, which clears it. `meadow.NullableValue(v)` sends `v`.

```go
// Rename a key. Its limits and allowlists stay as they are.
_, err := client.Keys.Update(ctx, keyID, meadow.KeyUpdate{Name: meadow.NullableValue("ci")})

// Remove its token limit, and change nothing else.
_, err = client.Keys.Update(ctx, keyID, meadow.KeyUpdate{MaxTokens: meadow.Null[int]()})
```

Only request types use `Nullable`. In a response, a field the API can send as `null` is a plain pointer, nil when the field is null or left out, or a slice or map that is nil:

```go
if sandbox.FailureReason != nil {
	fmt.Println("failed:", *sandbox.FailureReason)
}
```

### Commands

```go
result, err := sandbox.Exec(ctx, meadow.ExecRequest{Command: meadow.Argv("python", "-c", "print(1)")})
```

`meadow.Shell("...")` runs a string through `sh -c`. `meadow.Argv(...)` runs the list with no shell.

`ExecStream` returns the output as it is written. A stream that ends without an exit event, or with an error event, ends with a `*meadow.StreamError`:

```go
stream, err := sandbox.ExecStream(ctx, meadow.ExecRequest{Command: meadow.Shell("make test")})
if err != nil {
	return err
}
defer stream.Close()
for stream.Next() {
	event := stream.Event() // event.Event is "stdout", "stderr", then one "exit" with ExitCode
	fmt.Print(event.Data)
}
return stream.Err()
```

`meadow.WithCheck()` makes a command that exits with a code other than 0 return a `*meadow.ExitError`, with `ExitCode`, `Stdout` and `Stderr`. Its text holds the exit code and the size of each output, never the output itself:

```go
_, err := sandbox.Exec(ctx, meadow.ExecRequest{Command: meadow.Shell("make test")}, meadow.WithCheck())
var exitErr *meadow.ExitError
if errors.As(err, &exitErr) {
	fmt.Println("exit code", exitErr.ExitCode)
	fmt.Print(exitErr.Stderr)
}
```

On a stream, `meadow.WithStdout(fn)` and `meadow.WithStderr(fn)` call `fn` with each chunk as it is read. `stream.Wait()` reads the stream to its end and closes it, and returns the exit event, or a `*meadow.ExitError` with `WithCheck`:

```go
stream, err := sandbox.ExecStream(ctx, meadow.ExecRequest{Command: meadow.Shell("make test")},
	meadow.WithStdout(func(chunk string) { fmt.Print(chunk) }),
	meadow.WithStderr(func(chunk string) { fmt.Fprint(os.Stderr, chunk) }),
	meadow.WithCheck(),
)
if err != nil {
	return err
}
exit, err := stream.Wait()
```

`ExecBackground` starts a command and returns at once. Read its output with `client.Sandboxes.GetExec`, send input with `WriteStdin` and stop it with `KillExec`.

A background command started with `Tty: meadow.Ptr(true)` runs under a terminal. `sandbox.AttachExec(ctx, execID, nil)` returns a single-use `Ticket` and a `WebsocketURL`: open the WebSocket and send the ticket as its first message within 5 seconds. Pass `&meadow.AttachExecParams{Mode: meadow.Ptr(meadow.AttachExecParamsModeRead)}` to only watch. The ticket is a credential, so fmt prints it and the address hidden. It needs the `sandbox-pty` flag.

### Code interpreter

A sandbox created with `Capabilities: &[]string{"code_interpreter"}` (E2B and Daytona) runs code in a kept interpreter. Variables and imports stay for the next run in the same context:

```go
out, err := sandbox.Code.Run(ctx, meadow.CodeRunRequest{
	Language: meadow.CodeRunRequestLanguagePython,
	Code:     "x = 41\nx + 1",
})
if err != nil {
	return err
}
if out.Error != nil { // the code raised: out.Error.Name, Value and Traceback
	return fmt.Errorf("%s: %s", out.Error.Name, out.Error.Value)
}
fmt.Println(*out.Results[0].Text) // 42
```

`NewContext: meadow.Ptr(true)` makes a context and returns its `ContextID`; send it as `ContextID` on later runs. `Run` is sent once, so a retry never runs the code twice. It needs the `sandbox-code-interpreter` flag.

`RunStream` returns the output as it is written. Each event is `stdout`, `stderr`, `result`, `error` (what the code raised) or `done`. `Wait` reads it to the end and returns the whole result:

```go
stream, err := sandbox.Code.RunStream(ctx, meadow.CodeRunRequest{
	Language: meadow.CodeRunRequestLanguagePython,
	Code:     "for i in range(3): print(i)",
})
if err != nil {
	return err
}
defer stream.Close()
for stream.Next() {
	if ev := stream.Event(); ev.Event == "stdout" {
		fmt.Print(ev.Text)
	}
}
return stream.Err()
```

`sandbox.Code.ListContexts`, `DeleteContext` and `RestartContext` manage the contexts. `RunStream` and these three need the `sandbox-code-extras` flag too. fmt prints the output of a run as its length.

### Files

`sandbox.Files` holds every file operation of the sandbox, and `client.Files` the same ones with the sandbox id first:

```go
if err := sandbox.Files.Write(ctx, "/work/main.py", []byte("print(1)\n")); err != nil {
	return err
}
data, err := sandbox.Files.Read(ctx, "/work/main.py")
if err != nil {
	return err
}
fmt.Printf("%s", data)
```

`Write` and `Read` hold the file in memory; `Upload` and `Download` stream it. `UploadTar` and `DownloadTar` move a directory as an uncompressed tar. These are on for every account. `List` (a `*meadow.Page`), `Stat`, `Mkdir`, `Move` and `Delete` need the `sandbox-file-ops` flag; `Chmod` and `SearchContents` need `sandbox-file-ops-extras`; `Copy`, `SetPermissions`, `Symlink`, `Search`, `Find`, `Replace`, `ReadMany` and `WriteMany` need `sandbox-file-extras`; `SignLink` needs `sandbox-signed-file-urls`; and `Watch` needs `sandbox-file-watch`. `RevokeLinks` is never turned off.

```go
page, err := sandbox.Files.List(ctx, meadow.ListFilesParams{Path: "/work"})
if err != nil {
	return err
}
for entry, err := range page.All(ctx) {
	if err != nil {
		return err
	}
	fmt.Println(entry.Type, entry.Path)
}
```

`Watch` streams the changes to one directory. Call `Next` until it returns false, then `Err`, and always `Close`:

```go
watch, err := sandbox.Files.Watch(ctx, meadow.WatchFilesParams{Path: "/work"})
if err != nil {
	return err
}
defer watch.Close()
for watch.Next() {
	ev := watch.Event() // "ready", then "created", "modified" or "deleted" with Entry, then "end"
	if ev.Entry != nil {
		fmt.Println(ev.Event, ev.Entry.Path)
	}
}
return watch.Err()
```

The older flat methods still work and do the same: `UploadFile` is `Files.Write`, `DownloadFile` is `Files.Download` and `DownloadFileBytes` is `Files.Read`.

`UploadFile` writes bytes to a file in the sandbox. `DownloadFile` returns the file as an `io.ReadCloser` that streams it, so a large file never sits in memory; close it when done. `DownloadFileBytes` reads the whole file into a `[]byte`, as `download_file` and `downloadFile` do in Python and Node. Both stop at the client's download limit (2 GiB by default, `meadow.WithMaxDownloadBytes`).

`meadow.WithArchive("tar")` moves a directory as an uncompressed tar, with entries relative to the path and no top-level folder. On `UploadFile` the sandbox unpacks the tar into the directory, creating it. On `DownloadFile` and `DownloadFileBytes` it returns the directory as a tar. A directory read without it returns a 400.

```go
// Copy ./project (a tar you built with archive/tar) into the sandbox, run, and fetch the results.
if err := sandbox.UploadFile(ctx, "/work", projectTar, meadow.WithArchive("tar")); err != nil {
	return err
}
results, err := sandbox.DownloadFile(ctx, "/work/out", meadow.WithArchive("tar"))
if err != nil {
	return err
}
defer results.Close()
tr := tar.NewReader(results)
```

### Ports

`sandbox.Ports.Get(ctx, port)` returns the address and headers that reach a port. `sandbox.Ports.Publish(ctx, port, meadow.PortPublishRequest{Public: true})` makes it reachable from the internet, behind the `sandbox-public-ports` flag, and `Unpublish` makes it private again. `sandbox.Ports.ListForExec(ctx, execID)` lists the ports a background command listens on, behind the `blaxel-process-options` flag. The URL and headers grant access to the port: fmt prints them hidden.

### Create options

A create with no `Image`, `ImageID` or `SnapshotID` starts each provider's default image: `daytonaio/sandbox:0.11.0` on Daytona and `python:3.12-slim` on Modal. The sandbox's `Image` says which one it got. The other fields of `meadow.SandboxCreate` choose where it runs:

```go
sandbox, err := client.Sandboxes.Create(ctx, meadow.SandboxCreate{
	Capabilities: &[]string{"pause"}, // keep only providers that can pause it
	Isolation:    meadow.Ptr(meadow.SandboxCreateIsolationGvisor),
	Os:           meadow.Ptr(meadow.SandboxCreateOsLinux),
	Gpu:          meadow.GPU("H100"), // or meadow.GPUs(2, "H100", "A100")
	Provider: &meadow.SandboxRouting{
		Order:  &[]meadow.SandboxProviderRef{"daytona", "modal"},
		Only:   &[]meadow.SandboxProviderRef{"daytona", "modal"},
		Ignore: &[]meadow.SandboxRoutingIgnore{meadow.SandboxRoutingIgnoreE2B},
	},
}, &meadow.CreateSandboxParams{Wait: meadow.Ptr(true)})
```

`client.Providers.List` returns each provider's configurations (isolation, operating systems, GPU types, capabilities) and the meaning of each capability name. When the filters leave no provider, the create returns 400 `no_eligible_provider`, and `apiErr.Details["excluded"]` lists each provider left out and why. `Agent` and `AgentSignIn` start the sandbox with a coding agent signed in; store the sign-in first with `client.AgentCredentials.Put`.

`CreateBatch` starts up to 20 copies from one request and returns them in order. One `Idempotency-Key` covers the batch:

```go
sandboxes, err := client.Sandboxes.CreateBatch(ctx, 3, meadow.SandboxCreate{Image: meadow.Ptr("python:3.12-slim")}, nil)
var failed *meadow.SandboxFailedError
if errors.As(err, &failed) {
	// Some copies failed. failed.StartedIDs lists the ones that started: delete them if you do not want them.
	for _, id := range failed.StartedIDs {
		_, _ = client.Sandboxes.Delete(ctx, id)
	}
}
```

### Pause, snapshots and volumes

A sandbox created with `Capabilities: &[]string{"pause"}`, on a provider that can pause, can stop and keep its files. Its processes end. Commands, files, ports, SSH and the desktop return 409 while it is paused, and it still ends at its `ExpiresAt`:

```go
if err := sandbox.Pause(ctx, nil); err != nil { // sandbox.Status is now "paused"
	return err
}
if err := sandbox.Resume(ctx, nil); err != nil { // "running" again, same files
	return err
}
```

`Pause` and `Resume` take optional options, nil for none. `&meadow.SandboxPauseRequest{Force: meadow.Ptr(true)}` stops a Boat sandbox that cannot save its disk now, and loses what was written since the last save (`sandbox-force-pause` flag). `&meadow.SandboxResumeRequest{Reboot: meadow.Ptr(true)}` boots an E2B sandbox from disk and drops its saved memory (`e2b-resume-reboot` flag); `Resources` resumes a Boat sandbox at a new size (`sandbox-resize` flag).

A snapshot saves a running sandbox's files, and its memory with `Memory: meadow.Ptr(true)`. Start new sandboxes from it with `SnapshotID`. It stays on the provider and key of its sandbox, and so do sandboxes started from it:

```go
snap, err := sandbox.Snapshot(ctx, meadow.SnapshotCreate{Name: meadow.Ptr("after-setup")}, nil)
if err != nil {
	return err
}
snap, err = client.Snapshots.WaitReady(ctx, snap.ID, nil) // polls until "ready"
if err != nil {
	return err
}
restored, err := client.Sandboxes.Create(ctx, meadow.SandboxCreate{SnapshotID: &snap.ID}, &meadow.CreateSandboxParams{Wait: meadow.Ptr(true)})
```

`WaitReady` waits at most 10 minutes and polls every 2 seconds (`&meadow.WaitReadyParams{...}` changes both). It returns an error when the snapshot fails or expires, and keeps polling a status it does not know. `client.Snapshots.Delete` returns nil when the snapshot is gone, and the snapshot while the provider still holds a copy.

A volume is named storage that outlives a sandbox. Mount it with `Volumes` on a create, at most 8:

```go
vol, err := client.Volumes.Create(ctx, meadow.VolumeCreate{Name: "pip-cache"}, nil)
if err != nil {
	return err
}
sandbox, err := client.Sandboxes.Create(ctx, meadow.SandboxCreate{
	Volumes: &[]meadow.VolumeMount{{ID: vol.ID, Path: "/data"}},
}, &meadow.CreateSandboxParams{Wait: meadow.Ptr(true)})
```

`client.Volumes.Fork(ctx, volumeID, meadow.VolumeFork{Name: "copy"}, nil)` copies a ready Vercel volume into a new one, behind the `sandbox-volume-advanced` and `volumes-vercel` flags. On Modal, `sandbox.ReloadVolumes(ctx)` makes writes other sandboxes committed show up (`volume-reload` flag), and `sandbox.Mounts.Add` and `Remove` mount a directory snapshot into a running sandbox and take it out again (`modal-runtime-mount` flag).

The first create that mounts a volume binds it to one provider and one provider key. From then on every create that mounts it runs only there, with no fallback to another provider. `ReadOnly` works on Modal only, so a read-only mount leaves Daytona out. A snapshot does not include its sandbox's volumes. `client.Volumes.Delete` returns nil when the volume is gone, the volume with `Status` `"deleting"` while the provider delete runs, and 409 while a sandbox that has not ended still mounts it.

### Desktop

On Daytona, with an image that has the desktop packages (the default image has them), `GetDesktopScreen` returns a PNG of the screen and `SendDesktopInput` sends one click, drag, scroll, text or key press:

```go
png, err := sandbox.GetDesktopScreen(ctx)
err = sandbox.SendDesktopInput(ctx, meadow.DesktopInput{Type: meadow.DesktopInputTypeClick, X: meadow.Ptr(100), Y: meadow.Ptr(50)})
```

`SendDesktopInput` is sent once, so a retry never clicks twice. A sandbox without a desktop returns 400 `unsupported`.

`GetDesktopStream` returns a short-lived link to the live desktop, for a person or an agent to watch and drive. `Kind` is `novnc_page`, with a `URL` to open in a browser, or `vnc_websocket`, with only `WebsocketURL` for a VNC client of your own:

```go
link, err := sandbox.GetDesktopStream(ctx, &meadow.GetDesktopStreamParams{TTLSeconds: meadow.Ptr(900), ViewOnly: meadow.Ptr(true)})
```

The link is a bearer credential: anyone who holds it can use the desktop until `ExpiresAt`, with no Meadow key. `fmt` prints `URL` and `WebsocketURL` hidden. It is behind the `desktop-stream` feature flag; while that is off for your account the call returns a `*meadow.FeatureDisabledError`.

`sandbox.GetDesktopInfo` returns the displays and the cursor, and `sandbox.ListDesktopWindows` the open windows, behind the `desktop-extras` flag. So does `sandbox.Accessibility`, which reads the accessibility tree on Daytona and acts on its nodes:

```go
found, err := sandbox.Accessibility.FindNodes(ctx, meadow.DesktopA11YFindRequest{Role: meadow.Ptr("push button"), Name: meadow.Ptr("OK")})
if err != nil {
	return err
}
if len(found.Matches) == 0 {
	return nil
}
return sandbox.Accessibility.RunAction(ctx, meadow.DesktopA11YActionRequest{
	ID:   found.Matches[0].ID,
	Type: meadow.DesktopA11YActionRequestTypeInvoke,
})
```

`sandbox.Recordings` records the screen of a Daytona Linux sandbox, behind the `desktop-recordings` flag. The provider keeps the file inside the sandbox, so ending the sandbox deletes it:

```go
rec, err := sandbox.Recordings.Start(ctx, &meadow.DesktopRecordingStart{Label: meadow.Ptr("demo")})
if err != nil {
	return err
}
// ... drive the desktop ...
if _, err := sandbox.Recordings.Stop(ctx, rec.ID); err != nil {
	return err
}
video, err := sandbox.Recordings.Download(ctx, rec.ID) // an MP4 stream; close it
if err != nil {
	return err
}
defer video.Close()
```

### Forks, logs, metrics and sidecars

`sandbox.Fork` copies a running sandbox into up to 20 new ones and returns a `*meadow.Sandbox` for each, as `CreateBatch` does, failures included. It needs the `sandbox-fork` flag and a provider with the `fork` capability:

```go
forks, err := sandbox.Fork(ctx, meadow.SandboxForkCreate{Count: meadow.Ptr(2)}, &meadow.ForkSandboxParams{Wait: meadow.Ptr(true)})
if err != nil {
	return err
}
for _, fork := range forks {
	defer fork.Close()
}
```

`sandbox.ListLogs` returns the provider's log of the sandbox as a `*meadow.Page` (`sandbox-logs` flag), and `sandbox.GetMetrics` its CPU, memory and disk use (`sandbox-metrics` flag). A log line can hold anything the sandbox printed, so fmt prints each message as its length. `sandbox.Recover` asks the provider to recover a sandbox from an error state (`sandbox-recover` flag).

`sandbox.Sidecars` works on the sidecars a Modal sandbox declared at create (`modal-sidecars` flag): `List`, `Get`, `Start`, `Terminate`, `Exec`, `ReadFile` and `WriteFile`. `Exec` is sent once and fmt prints its output as its length.

### SSH

A sandbox created with `SSH: meadow.Ptr(true)` gives SSH credentials. `sandbox.SSH.Create(ctx, nil)` returns a new one each call, and fmt prints the username and private key hidden. With the `sandbox-ssh-providers` flag, `&meadow.SSHAccessRequest{TTLSeconds: meadow.Ptr(600)}` sets how long it works (60 to 86400 seconds), and `sandbox.SSH.Revoke(ctx)` revokes every credential of the sandbox. Daytona macOS and Modal cannot revoke and return 400.

### Networks, secrets and provider accounts

- `client.Networks` makes, lists and deletes private networks; a create joins one with `PrivateNetworkID` (`sandbox-private-network` flag).
- `client.EgressSecrets` stores a header value that the provider adds to a sandbox's outbound requests to chosen hosts, so the value never enters the sandbox. A create names them in `EgressSecrets`. `List` never returns a value.
- `client.MCPSecrets` stores the keys of the MCP servers an E2B sandbox's gateway calls, and `sandbox.CreateMCPToken` returns the gateway's URL and token (`e2b-mcp-gateway` flag).
- `client.ProviderWebhooks.CreateE2B` makes a receiver for E2B's sandbox lifecycle webhooks and returns its signing secret once. `ListE2B` and `DeleteE2B` manage them.
- `client.ProviderTemplates` lists and cleans up the templates Meadow built at a provider, and their tags (`e2b-template-management` flag).
- `client.Providers.GetAccountFacts` reads facts about the project's account at a provider, such as its balance or regions (`provider-account-facts` flag).
- `client.Images.GetBuildLogs` reads the build log of one provider build of an image (`image-build-logs` flag). fmt prints each line as its length.
- `client.ProviderKeys.SetZDR` and `DeleteZDR` store and remove your statement that a provider key keeps no content, for zero data retention calls (`zero-data-retention` flag).

```go
secret, err := client.EgressSecrets.Put(ctx, "github", meadow.EgressSecretPut{
	Header: meadow.Ptr("Authorization"),
	Value:  meadow.Ptr("Bearer " + os.Getenv("GITHUB_TOKEN")),
	Hosts:  []string{"api.github.com"},
})
if err != nil {
	return err
}
fmt.Println(secret.Name, secret.Hosts) // the value is never returned
```

fmt prints `Value` hidden, and an error never repeats it. Every secret, token, ticket and signed URL these calls return prints hidden too.

A few operations of the API have no method, because no program using the SDK calls them: the health and readiness probes, the spec itself, the webhook E2B sends to Meadow, Boat's browser sign-in, and minting a dashboard playground key.

### Feature flags, always-on sandboxes and network use

`client.Keys.GetCurrent` returns the key's `AccountID` and `Features`, a map of every feature flag and whether it is on for the key's account and project. A call that needs a flag that is off returns a `*meadow.FeatureDisabledError` (see [Errors](#errors)).

`Capabilities: &[]string{"always_on"}`, with `TimeoutSeconds` left out, asks for a sandbox with no end time. A project allows them with `MaxAlwaysOnSandboxes`. The sandbox reports `AlwaysOn`, `AlwaysOnWindow` (what Meadow holds and has charged) and `StatusReason` when Meadow paused it.

A sandbox read has `NetworkUsage` (bytes sent and received, and `EgressCap` once it reached its cap) and `Cost.EgressCost`. `MaxEgressGb` on a key or a project caps the data a sandbox may send; on an update, `meadow.Null[float64]()` removes the cap. `client.Providers.List` gives each provider's `Egress` price, and the usage report counts egress per provider.

### Agent sign-ins

`client.AgentCredentials` stores the sign-in of a coding agent in the project, so a create with `Agent` starts the sandbox signed in. Meadow never returns a stored sign-in; `List` shows the last four characters of each. An empty name acts on the sign-in named `default`:

```go
// The token that `claude setup-token` prints.
_, err := client.AgentCredentials.Put(ctx, meadow.AgentClaudeCode, "experts", token)
sandbox, err := client.Sandboxes.Create(ctx, meadow.SandboxCreate{
	Agent:       meadow.Ptr(meadow.SandboxCreateAgentClaudeCode),
	AgentSignIn: meadow.Ptr("experts"),
}, nil)
```

`Delete(ctx, agent, name)` removes one. These methods need the `admin` scope.

### Provider keys

A provider key belongs to one project. A project holds up to 10 named keys of each provider, `daytona` and `modal` included, tried in order. `ProviderKeys.List` returns one entry per key, with its `Name`, `Position` and `ProjectID`. `Set`, `Delete` and `Verify` act on the provider's first key. The named methods act on one key:

```go
batch, err := client.ProviderKeys.SetKey(ctx, meadow.ProviderSlugAnthropic, "batch", meadow.NamedProviderKeyWrite{
	Credentials:   &map[string]any{"api_key": os.Getenv("ANTHROPIC_BATCH_KEY")},
	AllowedModels: meadow.NullableValue([]string{"claude-haiku-4-5-20251001"}),
})
if err != nil {
	return err
}
// Try "batch" before "default".
keys, err := client.ProviderKeys.Reorder(ctx, meadow.ProviderSlugAnthropic, []string{"batch", "default"})
```

`UpdateKey` changes a key's name, position, models or `Disabled` and keeps its credential. `VerifyKey` checks it with the provider again, and `DeleteKey` removes it. A `daytona` or `modal` key with sandboxes still on it is not deleted: the call returns 409 `provider_key_in_use`, so disable it with `UpdateKey` until they end. In project routing, a `meadow.ProviderRef` names a provider (`"anthropic"`) or one of its keys (`"anthropic:batch"`).

These methods act on the keys of the project in context: the API key's own project, or for a session token the project in the `x-meadow-project` header. A session token must send that header on every provider key method but `List`, with `meadow.WithHeader("x-meadow-project", projectID)` on the call or `meadow.WithDefaultHeader` on the client. A key cannot move between projects. To use a credential in another project, store it there with `SetKey`.

`ListModalEnvironments` asks Modal which environments a Modal token can see, so you can pick the `environment` of a `modal` key before you store it. Meadow stores nothing, and the token is hidden when the request prints.

### Lists

`List` returns the first page, for sandboxes, images, keys, usage records and the audit log. `page.All(ctx)` yields every item and fetches the next pages as it goes:

```go
page, err := client.Sandboxes.List(ctx, &meadow.ListSandboxesParams{Status: meadow.Ptr(meadow.SandboxStatusRunning)})
if err != nil {
	return err
}
for sandbox, err := range page.All(ctx) {
	if err != nil {
		return err
	}
	fmt.Println(sandbox.ID)
}
```

To read page by page, range over `page.Pages(ctx)`, which yields this page and each one after it, or loop on `page.HasNextPage()` and `page.NextPage(ctx)`. They match `iter_pages` and `has_next_page` in Python and `hasNextPage` and `getNextPage` in Node:

```go
for page, err := range first.Pages(ctx) {
	if err != nil {
		return err
	}
	fmt.Println(len(page.Data), "on this page")
}
```

`page.Data`, `page.HasMore` and `page.NextCursor` hold one page. Each sandbox of a page is a `*meadow.Sandbox` handle, as `Get` returns, so `sandbox.Exec` and `sandbox.Delete` work on it. Projects, provider keys, members, invites and project members come in one list and return a slice.

### People and sign-in

The people operations act for a signed-in person, so they need that person's session token instead of an API key. Pass it with `meadow.WithSessionToken`:

```go
client, err := meadow.NewClient(meadow.WithSessionToken(sessionToken))
me, err := client.Me.Get(ctx)
```

- Session token only: `Members.List`, `Members.Update`, `Members.Remove`, `Invites.List`, `Invites.Create`, `Invites.Revoke`, `Invites.Resend`, `Invites.Accept`, `Me.Get`, `Me.GetPreferences` and `Me.SetPreferences`. An API key gets 403 `scope_missing`.
- No key at all: `Usage.GetPricing`, `Invites.GetLink` and `AccessRequests.Create`. The client still needs a credential to start, and it sends none on these calls.
- Every other method takes an API key or a session token. The project member methods, `ProviderKeys.Verify` and the named-key methods (`SetKey`, `UpdateKey`, `DeleteKey`, `VerifyKey`, `Reorder`) need the `admin` scope, or a person who is an owner or admin.

A client has one credential: `NewClient` returns an error when it gets both `WithAPIKey` and `WithSessionToken`, and with a session token it does not read `MEADOW_API_KEY`. The session token is hidden in printing and in errors the same way as the key. The server refuses `Idempotency-Key` on a session (400 `header_invalid`), so a client with a session token sends no automatic one: a key you pass with `WithIdempotencyKey` is still sent as given, and a sandbox create with no key is sent once on a 5xx or a lost connection. Person sign-in is a server setting: a server that has it off refuses a session token as an unknown key.

### Model calls

Point the official SDKs at Meadow and use your Meadow key. `client.OpenAIBaseURL()`, `client.AnthropicBaseURL()` and `client.GoogleBaseURL()` return the base URL each one needs, from the client's own base URL. The OpenAI SDK adds `/chat/completions` to its base URL, so its base URL ends in `/v1`. The Anthropic SDK adds `/v1/messages` and the Google Gen AI SDK adds `/v1beta/...`, so theirs have no `/v1`.

```go
import (
	"github.com/anthropics/anthropic-sdk-go"
	anthropicoption "github.com/anthropics/anthropic-sdk-go/option"
	"github.com/openai/openai-go/v3"
	openaioption "github.com/openai/openai-go/v3/option"
	"google.golang.org/genai"
)

key := os.Getenv("MEADOW_API_KEY")
openaiClient := openai.NewClient(
	openaioption.WithBaseURL(client.OpenAIBaseURL()), // https://api.usemeadow.ai/v1
	openaioption.WithAPIKey(key),
)
anthropicClient := anthropic.NewClient(
	anthropicoption.WithBaseURL(client.AnthropicBaseURL()), // no /v1
	anthropicoption.WithAPIKey(key),
)
googleClient, err := genai.NewClient(ctx, &genai.ClientConfig{
	APIKey:      key,
	HTTPOptions: genai.HTTPOptions{BaseURL: client.GoogleBaseURL()},
})
```

`client.Models.List` returns the models your key can reach now, with the providers that serve each one and the formats each accepts. `Models.Get` reads one model, and `Models.ListGemini` and `Models.GetGemini` read them in the Gemini format; those three are behind the `model-catalog-v2` flag and return a 404 while it is off. While the `provider-model-lists` flag is on, the list also holds the models of each stored provider key's own list, and `Warnings` names a key whose list could not be read.

```go
models, err := client.Models.List(ctx)
if err != nil {
	return err
}
for _, m := range models.Data {
	fmt.Println(m.ID)
}
```

[Use your existing tools](https://docs.usemeadow.ai/call-models/use-your-existing-tools) in the Meadow docs lists the model ids and the other tools.

`Usage.GetGeneration` reads one model call afterwards, in OpenRouter's generation shape: the provider that answered, the tokens, the latency and the cost. Pass Meadow's request id (the `x-request-id` header of the call) or the `id` in the provider's answer. The record is written when the call ends, so a lookup right after the answer can return a 404 with `Code` `generation_not_found` for a moment.

```go
gen, err := client.Usage.GetGeneration(ctx, completion.ID)
if err != nil {
	return err
}
fmt.Println(*gen.ProviderName, *gen.TotalCost)
```

A project's `Routing.Models` (`meadow.ProjectModelRouting`), and each `meadow.ModelRouting` in its `PerModel`, set the providers its model calls may use. `Sort` orders them by list price, cheapest first. `MaxPrice` skips a provider whose list price per million tokens is above a cap. A cap is a `json.Number`, so a decimal such as `"0.25"` keeps its exact value.

```go
var byPrice meadow.ModelRoutingSort
_ = byPrice.FromModelRoutingSortBy(meadow.ModelRoutingSortByPrice) // or FromModelRoutingSortOptions
_, err := client.Projects.Update(ctx, projectID, meadow.ProjectUpdate{
	Routing: &meadow.ProjectRouting{Models: &meadow.ProjectModelRouting{
		Sort:     &byPrice,
		MaxPrice: &meadow.ModelRoutingMaxPrice{Prompt: meadow.Ptr(json.Number("1")), Completion: meadow.Ptr(json.Number("4"))},
	}},
})
```

When no provider is under the cap, a model call returns 404 `no_provider_under_max_price`.

## Configuration

`meadow.NewClient` takes options:

| Option | Default | What it sets |
| --- | --- | --- |
| `WithAPIKey(key)` | `MEADOW_API_KEY` | The key. A client needs this or `WithSessionToken`. |
| `WithSessionToken(token)` | none | A signed-in person's session token, sent in place of a key. See [People and sign-in](#people-and-sign-in). |
| `WithDefaultHeader(name, value)` | none | A header on every call. `WithHeader` on a call replaces it. It cannot set `Authorization`. |
| `WithBaseURL(url)` | `MEADOW_BASE_URL`, else `https://api.usemeadow.ai` | The address of the API, with no `/v1`. |
| `WithAllowInsecureHTTP()` | off | Allows `http` on a host that is not loopback. The key then travels in clear text. |
| `WithHTTPClient(hc)` | a new `http.Client` | The HTTP client. Its transport, timeout and cookie jar are kept; redirects are refused. |
| `WithMaxRetries(n)` | 2 | Retries after the first try. 0 turns them off. Below 0, `NewClient` returns an error. |
| `WithTimeout(d)` | 60 seconds | The deadline of a call. See [Timeouts](#timeouts). |
| `WithMaxResponseBytes(n)` | 32 MiB | The largest JSON response read. |
| `WithMaxDownloadBytes(n)` | 2 GiB | The largest file `DownloadFile` and `DownloadFileBytes` read. |

A custom base URL receives your key: set it only to a host you trust. The base URL must use `https`. `http` is accepted only for `localhost`, `127.0.0.0/8` and `::1`, or with `meadow.WithAllowInsecureHTTP()`. A base URL with user info, a query or a fragment is refused, and `MEADOW_BASE_URL` goes through the same check. A base URL with a path, such as `https://gateway.example/meadow`, keeps it: calls go to `https://gateway.example/meadow/v1/...`.

### Options for one call

Every method takes `meadow.RequestOption` values after its own arguments:

| Option | What it does |
| --- | --- |
| `WithIdempotencyKey(key)` | Sets the `Idempotency-Key` header. Send a create again with the same key after an error, and the server makes no second key, project, image, sandbox or background command. |
| `WithHeader(name, value)` | Adds a header, replacing a `WithDefaultHeader` or SDK value of the same name. It cannot set `Authorization`. An `Idempotency-Key` header counts as your key, as `WithIdempotencyKey` does, and `WithIdempotencyKey` wins when both are set. |
| `WithRequestTimeout(d)` | Replaces the call's deadline. 0 or less leaves only the context. |
| `WithRequestMaxRetries(n)` | Replaces `WithMaxRetries` for the call. Below 0, the call returns an error before any request. |
| `WithRequestID(&id)` | Stores the `x-request-id` of the call's last response, on a success or an error. |
| `WithArchive(format)` | `UploadFile`, `DownloadFile` and `DownloadFileBytes` only: move a directory as an archive (`"tar"`). See [Files](#files). |

```go
var requestID string
key, err := client.Keys.Create(ctx, meadow.KeyCreate{ProjectID: projectID},
	meadow.WithIdempotencyKey(idempotencyKey), meadow.WithRequestID(&requestID))
```

On `Sandboxes.Create`, `Sandboxes.CreateBatch`, `Sandboxes.Snapshot`, `Volumes.Create` and `Images.Create`, `IdempotencyKey` in the params wins when both are set. A create with neither gets a random key, the same across its retries.

## Errors

An error from the API is a `*meadow.Error` with `StatusCode`, `Type`, `Code`, `Param`, `Message`, `ProviderStatus`, `ProviderCode`, `Hint`, `DocsURL`, `RequestID`, `Attempts`, `Details` and the response `Header`:

```go
var apiErr *meadow.Error
if errors.As(err, &apiErr) && apiErr.Code == "sandbox_not_running" {
	// the sandbox ended; create a new one
}
```

`Message` is the server's message alone. `err.Error()` gives the status, the error code, the message and the request id, the same text as the Python and Node SDKs:

```text
404 sandbox_not_found: no such sandbox (request_id: req_123)
```

A missing code leaves only the status (`409: sandbox is not running`), and a missing request id leaves out the parenthesis. When the error has a `details` object, such as the providers a create left out with `no_eligible_provider`, `Details` holds it and the text adds it before the request id:

```text
400 no_eligible_provider: no provider in the route can serve this request: daytona (...) details: {"excluded":[{"detail":"...","provider":"daytona","reason":"isolation","requirement":"isolation"}]} (request_id: req_123)
```

When the API sends a `hint` (what to do) or a `docs_url` (a page about the error), `Hint` and `DocsURL` hold them, and the text adds them before the request id. Both are empty when the API sends neither. `Hint` is sanitized as `Message` is, and `DocsURL` keeps only an http or https link:

```text
400 image_missing: no image hint: Set image or image_id. docs: https://docs.usemeadow.ai/errors#image_missing (request_id: req_123)
```

No error text holds what the request sent, such as a body, an uploaded file's text or a key: an answer that echoes one shows `[redacted]` in its place.

A 403 `feature_disabled` is a `*meadow.FeatureDisabledError`, whose `Feature` names the flag that is off, such as `provider-blaxel`. It wraps the `*meadow.Error`, so `errors.As` to `*meadow.Error` and `IsPermissionDenied` still match:

```go
var off *meadow.FeatureDisabledError
if errors.As(err, &off) {
	fmt.Println("turned off for this account:", off.Feature)
}
```

```text
meadow: feature provider-blaxel is turned off: 403 feature_disabled: The Blaxel sandbox provider is turned off for this account or project (feature provider-blaxel) details: {"feature":"provider-blaxel"} (request_id: req_123)
```

A sandbox that fails to start is a `*meadow.SandboxFailedError`, not a `*meadow.Error`: the create was accepted, and the sandbox ended as `failed`. `Sandboxes.Create` returns it when the answer holds a failed sandbox (with `Wait`), `WaitRunning` when the sandbox it waits on fails, and `CreateBatch` when any copy failed. It has `SandboxID`, `Code` (the `failure_reason`), `SpendCode` (when a spend check left a macOS sandbox with no Mac), `RequestID` (the `x-request-id` of the answer that showed the failure), `Attempts`, and for a batch `Failed` and `StartedIDs`. It hides what the create sent, such as `Env` values, in its text and fields:

```go
var failed *meadow.SandboxFailedError
if errors.As(err, &failed) {
	fmt.Println(failed.Code, failed.RequestID) // image_pull_failed req_...
}
```

```text
meadow: sandbox sbx_123 failed: image_pull_failed (request id req_456): daytona: <what the provider said>
```

An `error` event of an `ExecStream` ends it with a `*meadow.StreamError`, whose `Err` is a `*meadow.Error` with no status: `StatusCode` is 0. Its text starts at the code (`server_restarting: restart (request_id: req_7)`), and the status helpers below report false for it. Branch on `Err.Type` and `Err.Code`. `RequestID` is the stream's `x-request-id` when the event names none.

`meadow.IsNotFound(err)`, `IsConflict`, `IsRateLimited`, `IsPermissionDenied`, `IsAuthentication`, `IsBadRequest`, `IsUnprocessable` and `IsInternalServer` (any 5xx) test the status. No response at all is a `*meadow.ConnectionError`, and a call that ran past its deadline is a `*meadow.TimeoutError`. When your own context ends the call, the error is the context's error. The message of a connection or timeout error is fixed: "connection failed" when no connection opened, "connection reset" when it was lost, "closing the connection failed" for a failed `Close`, and "request timed out". It never includes the cause, which a custom transport or a proxy can fill with a header or a key. `errors.Is` and `errors.As` still reach the raw cause through `Unwrap` and the `Err` field: do not log `Err` where a credential must not appear.

Test for these errors with `errors.Is`:

| Error | Returned when |
| --- | --- |
| `meadow.ErrNoAPIKey` | `NewClient` finds no API key and no session token. |
| `meadow.ErrInvalidParam` | An id or a port that a method puts in the URL is not valid. No request is sent. |
| `meadow.ErrResponseTooLarge` | A response or a download is larger than the client allows. |

Quote the request id when you report a problem: `RequestID` on an error, and `meadow.WithRequestID(&id)` for a call that succeeded.

## Retries

A call is sent at most 3 times: the first try and 2 retries. `meadow.WithMaxRetries(n)` changes that for the client and `meadow.WithRequestMaxRetries(n)` for one call.

- A 429 is retried for every call, after the seconds in `retry-after`, or with exponential backoff and jitter when there is none. A `retry-after` above 60 seconds is returned as the error.
- A 5xx or a lost connection is retried for calls that are safe to repeat. A call that ran past its deadline is not retried, because one deadline covers every try. These are sent once: running a command, writing stdin, a desktop input, creating a project, creating an image, minting a key, rotating a key, a project update that rotates the webhook secret, creating or accepting an invite, and asking for access.
- A 503 `server_restarting` or `database_unavailable` with `x-should-retry: true` is retried for every call.
- A connection that could not be opened is retried for every call.

Sandbox, snapshot, volume and image creates carry one `Idempotency-Key` across their retries, so a retry cannot start a second sandbox. An image create is still sent once on a 5xx, because the server does not save a failed create for replay: list the images before you create it again. To send a create again yourself, pass the same `meadow.WithIdempotencyKey`.

## Timeouts

One deadline covers a whole call: every try, the waits between retries, and the read of the last byte of the response. It is 60 seconds by default (`meadow.WithTimeout`), and `meadow.WithRequestTimeout` changes it for one call. A blocking command gets its own `TimeoutSeconds` (600 by default) plus 30 seconds, and a sandbox, snapshot or image create with `Wait` gets its `WaitTimeoutSeconds` plus 30 seconds. `Images.CreateBuildContext` gets 10 minutes, unless `WithTimeout` or `WithRequestTimeout` sets a deadline.

Two calls stream, and work differently:

- `ExecStream` has no deadline of the SDK's own. The command's `TimeoutSeconds` ends it, and the context or `Close` ends it sooner.
- `DownloadFile` uses the timeout as the most time to wait for the answer, and then as the most time one `Read` of the file may wait. A large file takes as long as it keeps arriving, and time you spend between reads does not count. A stall longer than the timeout returns a `*meadow.TimeoutError` from `Read`. Bound the whole download with the context.

The context ends any call sooner.

## Security

- Redirects are never followed. A 3xx answer is returned as a `*meadow.Error` that names the status and only `scheme://host[:port]` of the place it pointed to, or "an unreadable location" for a `Location` that is empty, does not parse, or is not http or https. The message goes through the same sanitizer as the error fields. Your key and request bodies never reach another address. A client you pass with `meadow.WithHTTPClient` is copied with a `CheckRedirect` that refuses redirects, and its transport is wrapped so `net/http` never reads `Location`. The raw value stays in `Error.Header` as `Meadow-Sdk-Original-Location`.
- A base URL that is refused is never repeated in the error, which says only what is wrong.
- Printing never shows a secret. `%v`, `%+v`, `%#v`, `String` and `encoding/json` on a `meadow.Client` show only the scheme, host and port of the base URL, never its path, and leave out the key. `BaseURL()` returns the full value. A `*meadow.ExecStream` prints its state only, and the reader `DownloadFile` returns prints its limits only. Every value a public function returns, except the `Option` values of the `With` functions, has a `Format` that prints no key, by value or by pointer: the services, pages, sandbox handles, streams and the download reader included. No value you receive holds the key: only the client does. Every error type (`*meadow.Error`, `*meadow.ConnectionError`, `*meadow.TimeoutError`, `*meadow.StreamError`, `*meadow.SandboxFailedError`, `*meadow.FeatureDisabledError`) prints and marshals only sanitized text, by value or by pointer, and every string of `Error.Attempts` and `Error.Details` is sanitized. These fields print `[redacted]`: `Secret` on `meadow.CreatedKey` and `meadow.RotatedKey`, `WebhookSecret` on `meadow.Project`, `Username` and `PrivateKey` on `meadow.SSHAccess` (on some providers the username is the credential), `URL` and `Headers` on `meadow.PortAccess`, the values of `Credentials` on `meadow.ProviderKeyWrite`, the values of `Env` on `meadow.SandboxCreate` and `meadow.ExecRequest`, registry passwords, `Credential` on `meadow.AgentCredentialPut`, `TokenID` and `TokenSecret` on `meadow.ModalEnvironmentsRequest`, `URL` and `WebsocketURL` on `meadow.DesktopStream`, and the values in `Details.Values` on `meadow.AuditLog`. Command output (`Stdout` and `Stderr` on `meadow.ExecResult` and `meadow.Exec`, `Data` on `meadow.ExecEvent`) and the `Text` of a `meadow.DesktopInput` print as their length. `encoding/json` still writes the real values, so a response holds its secret: do not log its JSON.
- Error fields are sanitized. `Type`, `Code`, `Param`, `Message` and `RequestID` hold only what the server sent as a string. First, every value the request sent becomes `[redacted]`: its header values (except `Accept`, `Content-Type` and `User-Agent`), its query values, and every string of a JSON request body of 8 characters or more, or of 4 or more under a credential field (`credentials`, `credential`, `password`, `env`, `secret`, `private_key`, `webhook_secret`, `token`, `token_id`, `token_secret`, `api_key`). A `*meadow.SandboxFailedError` hides the strings of the create's body the same way. An error event of an `ExecStream` is sanitized the same way with the values of its `ExecRequest`. Then your key and anything shaped like a credential become `[redacted]`. Control characters are escaped as `\uXXXX`, and the result is cut to 500 characters for `Message` and 128 for the others. Matching is on exact text: a secret the request did not send, such as a provider key the server already holds, is hidden only when it has a known credential shape, and the bytes of an upload or a build context are not matched. `Error.Body` and `Error.Header` are raw and unsanitized: `fmt` and `encoding/json` leave them out.
- Ids are checked before a request. An id in a URL must be 1 to 256 characters of letters, digits, `.`, `_`, `:` and `-`, and not `.` or `..`. A port must be 1 to 65535. Anything else returns an error wrapping `meadow.ErrInvalidParam` with no request sent. The error names the parameter, never its value, and a failed `WaitRunning` says "the sandbox" without its id.
- Streams are bounded. A line over 1 MiB or an event over 4 MiB ends an `ExecStream` with a `*meadow.StreamError` and closes the connection. An error answer is read up to 1 MiB. An `exit` event must carry an `exit_code` that is an integer from 0 to 255: anything else ends the stream with a `*meadow.StreamError`, because the command's outcome is unknown. `Close`, or cancelling the context, ends the request.
- Responses are bounded. A JSON response is read up to 32 MiB, counted after decompression (`meadow.WithMaxResponseBytes`). `DownloadFile` streams the file to you without holding it in memory, `DownloadFileBytes` reads it into memory, and both stop at 2 GiB (`meadow.WithMaxDownloadBytes`). Past either limit the call returns an error wrapping `meadow.ErrResponseTooLarge` and closes the connection. `WithMaxResponseBytes` takes 1 byte to 1 GiB and `WithMaxDownloadBytes` 1 byte to 1 TiB (`meadow.MaxResponseBytesLimit`, `meadow.MaxDownloadBytesLimit`); a value outside makes `NewClient` return an error. A call with no response body (such as `Keys.Revoke`) still reads the body within the limit, and a read that fails or runs past the deadline is returned as an error. A read that fails during a download is a `*meadow.ConnectionError` or `*meadow.TimeoutError`. A `Close` of a download or a stream that fails returns the error that stopped it, when there was one, and otherwise a `*meadow.ConnectionError`.
- `Retry-After` must be a finite number of seconds that is not negative, or an HTTP date. A value above 60 seconds is returned as the error.

## Supported Go versions

This module supports the two newest Go releases, as the Go project does: Go 1.26 and Go 1.27 today. CI tests Go 1.26.0, the lowest version `go.mod` declares, and the newest Go 1.27. Dropping a Go version is a minor release before 1.0.

## Versioning

The module follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html). A version is a git tag such as `v0.1.0`. Before 1.0.0 a minor version can break the API, and [CHANGELOG.md](CHANGELOG.md) says how. From 1.0.0 only a major version can.

## Examples

`examples/quickstart`, `examples/stream`, `examples/pagination` and `examples/code` run against a live Meadow:

```bash
MEADOW_API_KEY=mdw_... go run ./examples/stream
```

## Contributing

[CONTRIBUTING.md](CONTRIBUTING.md) explains how to regenerate the code, take a new API spec and run the tests. Report a security problem as [SECURITY.md](SECURITY.md) says.

## Licence

Apache-2.0. See [LICENSE](LICENSE). The generated code and the dependencies are listed with their licences in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
