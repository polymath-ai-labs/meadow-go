# Meadow Go SDK

The Go SDK for the [Meadow](https://docs.usemeadow.ai) API: machines, bus channels, snapshots, volumes, private networks, egress secrets, machine secrets, images, machine providers, projects, keys, provider keys, personal API keys, agent sign-ins, agent profiles, usage, budgets, the audit log, and the people of an account. Its enums name all 53 providers Meadow knows, model and machine providers both. It has a method for every operation in `openapi.yaml`. A few newer machine routes, such as sidecars, desktop recordings and the StarSling provider routes, are left out of that copy until they get a method.

Version 0.5.6. The full API reference is at [docs.usemeadow.ai](https://docs.usemeadow.ai), and the Go reference for this module is on [pkg.go.dev](https://pkg.go.dev/github.com/polymath-ai-labs/meadow-go).

Model calls are not in this SDK. Meadow serves the OpenAI Chat Completions, OpenAI Responses and Anthropic Messages formats, so keep the official OpenAI and Anthropic Go SDKs for those and pass your Meadow key (see [Model calls](#model-calls)).

## Install

Needs Go 1.26 or newer.

```bash
go get github.com/polymath-ai-labs/meadow-go@v0.5.6
```

## Set your key

```bash
export MEADOW_API_KEY="mdw_..."
```

`meadow.NewClient` trims spaces, tabs and line breaks from both ends of the key, so a key read from a file works as it is. A key of only whitespace counts as none (`meadow.ErrNoAPIKey`), and a key with a line break or a NUL character inside is an error whose text never holds the key.

`MEADOW_BASE_URL` is optional. Without it the client calls `https://api.usemeadow.ai`. `meadow.WithAPIKey` and `meadow.WithBaseURL` set both in code. The people operations take a signed-in person's session token instead: see [People and sign-in](#people-and-sign-in).

The project needs a stored key for a machine provider (Daytona, Modal or E2B) before it can create a machine. See the Quickstart in the [Meadow docs](https://docs.usemeadow.ai), step 2.

## Quickstart

Create a machine, run a command, copy a file in and out, then delete the machine. In a new folder:

```bash
go mod init example.com/hello
go get github.com/polymath-ai-labs/meadow-go
```

Save this as `main.go` and run `go run .`:

```go
// Command quickstart creates a machine, runs a command in it, copies a file
// in and out, then deletes the machine.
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

	machine, err := client.Machines.Create(ctx, meadow.MachineCreate{
		Name:  meadow.Ptr("my-first-machine"),
		Image: meadow.Ptr("python:3.12-slim"),
		// The smallest size: 1 CPU and 1024 MB. The default is 2 CPU and 4096 MB.
		Resources:      &meadow.Resources{CPU: meadow.Ptr(1.0), MemoryMb: meadow.Ptr(1024)},
		TimeoutSeconds: meadow.Ptr(600),
	}, &meadow.CreateMachineParams{Wait: meadow.Ptr(true)})
	if err != nil {
		return err
	}
	defer machine.Close() // deletes the machine
	if machine.Status != meadow.MachineStatusRunning {
		return fmt.Errorf("machine %s is %s", machine.ID, machine.Status)
	}
	fmt.Println("machine", machine.ID, "is running")

	result, err := machine.Exec(ctx, meadow.ExecRequest{
		Command: meadow.Shell("python --version && echo hello from the machine"),
	})
	if err != nil {
		return err
	}
	fmt.Print("exit code ", result.ExitCode, "\n", result.Stdout)

	if err := machine.UploadFile(ctx, "/tmp/greeting.txt", []byte("hello from my machine\n")); err != nil {
		return err
	}
	file, err := machine.DownloadFile(ctx, "/tmp/greeting.txt")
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
machine mch_... is running
exit code 0
Python 3.12.13
hello from the machine
downloaded: hello from my machine
```

`defer machine.Close()` deletes the machine when `run` returns, on an error too. `TimeoutSeconds` ends it after ten minutes if your program dies first.

## Usage

The client has one field per group of operations:

| Field | Methods |
| --- | --- |
| `Machines` | `Create`, `CreateBatch`, `Get`, `List`, `PreviewRoute`, `Update`, `Delete`, `Exec`, `ExecStream`, `ExecBackground`, `GetExec`, `KillExec`, `WriteStdin`, `GetPortAccess`, `PublishPort`, `UnpublishPort`, `CreateSSHAccess`, `RevokeSSHAccess`, `UploadFile`, `DownloadFile`, `DownloadFileBytes`, `ListFiles`, `StatFile`, `DeleteFile`, `MoveFile`, `CopyFile`, `MakeDirectory`, `WaitRunning`, `Pause`, `Resume`, `Recover`, `Fork`, `Snapshot`, `AttachAgentSignIn`, `DetachAgentSignIn`, `RotateAgentSignIn`, `AttachMachineSecret`, `SendInboxMessage`, `ListInboxMessages`, `AckInboxMessage`, `RunCode`, `Logs`, `Metrics`, `ReloadVolumes`, `GetDesktopScreen`, `SendDesktopInput`, `DesktopActions`, `GetDesktopStream` |
| `Bus` | `CreateChannel`, `ListChannels`, `DeleteChannel`, `PostMessage`, `ListMessages` |
| `Snapshots` | `List`, `Get`, `Delete`, `WaitReady` |
| `Volumes` | `Create`, `List`, `Get`, `Delete` |
| `Networks` | `Create`, `List`, `Get`, `Delete` |
| `EgressSecrets` | `List`, `Put`, `Delete` |
| `MachineSecrets` | `List`, `Put`, `Delete` |
| `Providers` | `List`, `Get` |
| `Images` | `Create` (from a Dockerfile), `Register` (an image you already have at a provider), `Get`, `List`, `Delete`, `CreateBuildContext` |
| `Projects` | `Create`, `Get`, `List`, `Update`, `Delete`, `ListMembers`, `AddMember`, `RemoveMember`, `GetAlertPreferences`, `SetAlertPreferences`, `CopyAgentCredentials`, `StartAgentLogin`, `GetAgentLogin`, `CancelAgentLogin`, `SubmitAgentLoginCode` |
| `Keys` | `Create`, `Get`, `GetCurrent`, `List`, `Update`, `Rotate`, `Revoke` |
| `ProviderKeys` | `List`, `Set`, `Delete`, `Verify` for a provider's first key, `SetKey`, `UpdateKey`, `DeleteKey`, `VerifyKey` for a named key, `Reorder`, `ListModalEnvironments` |
| `AgentCredentials` | `List`, `Put`, `Rename`, `Delete`, `Verify` |
| `AgentProfiles` | `List`, `Create`, `Get`, `Update`, `Delete` |
| `UserAPIKeys` | `List`, `Put`, `Delete` |
| `UserAgentLogins` | `Start`, `Get`, `Cancel`, `SubmitCode` |
| `Usage` | `Get`, `ListRequests`, `GetGeneration`, `GetPricing`, `GetRetention` |
| `Budgets` | `Get`, `Set`, `Delete` for the account, `GetProject`, `SetProject`, `DeleteProject` for a project |
| `AuditLogs` | `List` |
| `Members` | `List`, `Update`, `Remove` (session token only) |
| `Invites` | `List`, `Create`, `Revoke`, `Resend`, `Accept` (session token only), `GetLink` (no key) |
| `Me` | `Get`, `GetPreferences`, `SetPreferences` (session token only) |
| `AccessRequests` | `Create` (no key) |

The method names are the same in the Go, Python and Node SDKs, in each language's casing: `client.Machines.CreateSSHAccess` here is `client.machines.create_ssh_access` in Python and `client.machines.createSSHAccess` in Node.

`Machines.PreviewRoute` takes the body of a create and returns the providers that create would try, in order, and the ones it would leave out, with the reason. It creates nothing and calls no provider.

`Machines.WaitRunning` and `machine.WaitRunning` poll until the machine runs. They wait at most 5 minutes and poll every second, as the Python and Node SDKs do; `&meadow.WaitRunningParams{Timeout: ..., Interval: ...}` changes both, and a deadline on the context ends the wait sooner. A machine that fails returns a `*meadow.MachineFailedError` (see [Errors](#errors)). A status the SDK does not know counts as not running yet, so the wait goes on until the timeout; it never returns success for one.

The request and response types, such as `meadow.MachineCreate` and `meadow.MachineObject`, are generated from `openapi.yaml`. Optional fields are pointers: `meadow.Ptr(v)` makes one.

### Updates send only what you set

An optional field that the API also accepts as `null` is a `meadow.Nullable[T]`. It has three states. Its zero value is left out of the request, so the server keeps the field. `meadow.Null[T]()` sends `null`, which clears it. `meadow.NullableValue(v)` sends `v`.

```go
// Rename a key. Its limits and allowlists stay as they are.
_, err := client.Keys.Update(ctx, keyID, meadow.KeyUpdate{Name: meadow.NullableValue("ci")})

// Remove its token limit, and change nothing else.
_, err = client.Keys.Update(ctx, keyID, meadow.KeyUpdate{MaxTokens: meadow.Null[int]()})

// Set a machine's idle timeout, or clear it with meadow.Null[int]().
_, err = client.Machines.Update(ctx, machineID, meadow.MachineUpdate{IdleTimeoutSeconds: meadow.NullableValue(600)})
```

Only request types use `Nullable`. In a response, a field the API can send as `null` is a plain pointer, nil when the field is null or left out, or a slice or map that is nil:

```go
if machine.FailureReason != nil {
	fmt.Println("failed:", *machine.FailureReason)
}
```

### Commands

```go
result, err := machine.Exec(ctx, meadow.ExecRequest{Command: meadow.Argv("python", "-c", "print(1)")})
```

`meadow.Shell("...")` runs a string through `sh -c`. `meadow.Argv(...)` runs the list with no shell.

`ExecStream` returns the output as it is written. A stream that ends without an exit event, or with an error event, ends with a `*meadow.StreamError`:

```go
stream, err := machine.ExecStream(ctx, meadow.ExecRequest{Command: meadow.Shell("make test")})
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

`ExecBackground` starts a command and returns at once. Read its output with `client.Machines.GetExec`, send input with `WriteStdin` and stop it with `KillExec`.

### Files

`UploadFile` writes bytes to a file in the machine. `DownloadFile` returns the file as an `io.ReadCloser` that streams it, so a large file never sits in memory; close it when done. `DownloadFileBytes` reads the whole file into a `[]byte`, as `download_file` and `downloadFile` do in Python and Node. Both stop at the client's download limit (2 GiB by default, `meadow.WithMaxDownloadBytes`).

`ListFiles` lists a directory a page at a time, and `StatFile` reads one entry without following a link. `MakeDirectory`, `MoveFile`, `CopyFile` and `DeleteFile` change the tree. These calls are behind the `sandbox-file-ops` feature flag (`CopyFile` behind `sandbox-file-extras`).

`meadow.WithArchive("tar")` moves a directory as an uncompressed tar, with entries relative to the path and no top-level folder. On `UploadFile` the machine unpacks the tar into the directory, creating it. On `DownloadFile` and `DownloadFileBytes` it returns the directory as a tar. A directory read without it returns a 400.

```go
// Copy ./project (a tar you built with archive/tar) into the machine, run, and fetch the results.
if err := machine.UploadFile(ctx, "/work", projectTar, meadow.WithArchive("tar")); err != nil {
	return err
}
results, err := machine.DownloadFile(ctx, "/work/out", meadow.WithArchive("tar"))
if err != nil {
	return err
}
defer results.Close()
tr := tar.NewReader(results)
```

### Create options

A create with no `Image`, `ImageID` or `SnapshotID` starts each provider's default image: `daytonaio/sandbox:0.11.0` on Daytona and `python:3.12-slim` on Modal. The machine's `Image` says which one it got. The other fields of `meadow.MachineCreate` choose where it runs:

```go
machine, err := client.Machines.Create(ctx, meadow.MachineCreate{
	Capabilities: &[]string{"pause"}, // keep only providers that can pause it
	Isolation:    meadow.Ptr(meadow.MachineCreateIsolationGvisor),
	Os:           meadow.Ptr(meadow.MachineCreateOsLinux),
	Gpu:          meadow.GPU("H100"), // or meadow.GPUs(2, "H100", "A100")
	Provider: &meadow.MachineRouting{
		Order:  &[]meadow.MachineProviderRef{"daytona", "modal"},
		Only:   &[]meadow.MachineProviderRef{"daytona", "modal"},
		Ignore: &[]meadow.MachineRoutingIgnore{meadow.MachineRoutingIgnoreE2B},
	},
}, &meadow.CreateMachineParams{Wait: meadow.Ptr(true)})
```

`client.Providers.List` returns each provider's configurations (isolation, operating systems, GPU types, capabilities) and the meaning of each capability name. When the filters leave no provider, the create returns 400 `no_eligible_provider`, and `apiErr.Details["excluded"]` lists each provider left out and why. `Agent` and `AgentSignIn` start the machine with a coding agent signed in; store the sign-in first with `client.AgentCredentials.Put`.

To target only your own enrolled BYOC hosts, set `Isolation: meadow.Ptr(meadow.MachineCreateIsolationHost)` together with `Provider: &meadow.MachineRouting{Only: &[]meadow.MachineProviderRef{"byoc"}}` (`isolation: "host"` alone can still route to paid providers). For paid overflow after BYOC, set `Provider.Order` starting with `"byoc"` and set `provider.options.byoc.mode` to `"owned_first"`.

`CreateBatch` starts up to 20 copies from one request and returns them in order. One `Idempotency-Key` covers the batch:

```go
machines, err := client.Machines.CreateBatch(ctx, 3, meadow.MachineCreate{Image: meadow.Ptr("python:3.12-slim")}, nil)
var failed *meadow.MachineFailedError
if errors.As(err, &failed) {
	// Some copies failed. failed.StartedIDs lists the ones that started: delete them if you do not want them.
	for _, id := range failed.StartedIDs {
		_, _ = client.Machines.Delete(ctx, id)
	}
}
```

### Pause, snapshots and volumes

A machine created with `Capabilities: &[]string{"pause"}`, on a provider that can pause, can stop and keep its files. Its processes end. Commands, files, ports, SSH and the desktop return 409 while it is paused, and it still ends at its `ExpiresAt`:

```go
if err := machine.Pause(ctx); err != nil { // machine.Status is now "paused"
	return err
}
if err := machine.Resume(ctx); err != nil { // "running" again, same files
	return err
}
```

A snapshot saves a running machine's files, and its memory with `Memory: meadow.Ptr(true)`. Start new machines from it with `SnapshotID`. It stays on the provider and key of its machine, and so do machines started from it:

```go
snap, err := machine.Snapshot(ctx, meadow.SnapshotCreate{Name: meadow.Ptr("after-setup")}, nil)
if err != nil {
	return err
}
snap, err = client.Snapshots.WaitReady(ctx, snap.ID, nil) // polls until "ready"
if err != nil {
	return err
}
restored, err := client.Machines.Create(ctx, meadow.MachineCreate{SnapshotID: &snap.ID}, &meadow.CreateMachineParams{Wait: meadow.Ptr(true)})
```

`WaitReady` waits at most 10 minutes and polls every 2 seconds (`&meadow.WaitReadyParams{...}` changes both). It returns an error when the snapshot fails or expires, and keeps polling a status it does not know. `client.Snapshots.Delete` returns nil when the snapshot is gone, and the snapshot while the provider still holds a copy.

A volume is named storage that outlives a machine. Mount it with `Volumes` on a create, at most 8:

```go
vol, err := client.Volumes.Create(ctx, meadow.VolumeCreate{Name: "pip-cache"}, nil)
if err != nil {
	return err
}
machine, err := client.Machines.Create(ctx, meadow.MachineCreate{
	Volumes: &[]meadow.VolumeMount{{ID: vol.ID, Path: "/data"}},
}, &meadow.CreateMachineParams{Wait: meadow.Ptr(true)})
```

The first create that mounts a volume binds it to one provider and one provider key. From then on every create that mounts it runs only there, with no fallback to another provider. `ReadOnly` works on Modal only, so a read-only mount leaves Daytona out. A snapshot does not include its machine's volumes. `client.Volumes.Delete` returns nil when the volume is gone, the volume with `Status` `"deleting"` while the provider delete runs, and 409 while a machine that has not ended still mounts it.

### Desktop

On a machine whose provider configuration supports the `desktop` capability (Linux or macOS), `GetDesktopScreen` returns a PNG of the screen and `SendDesktopInput` sends one click, drag, scroll, text or key press:

```go
png, err := machine.GetDesktopScreen(ctx)
err = machine.SendDesktopInput(ctx, meadow.DesktopInput{Type: meadow.DesktopInputTypeClick, X: meadow.Ptr(100), Y: meadow.Ptr(50)})
```

`SendDesktopInput` is sent once, so a retry never clicks twice. A machine without a desktop returns 400 `unsupported`.

`GetDesktopStream` returns a short-lived link to the live desktop, for a person or an agent to watch and drive. `Kind` is `meadow_proxy` (with a viewer `URL` for a browser, plus `WebsocketURL` and a single-use `Ticket` for a custom VNC client), `novnc_page` (a direct browser `URL`), or `vnc_websocket` (`WebsocketURL` only):

```go
link, err := machine.GetDesktopStream(ctx, &meadow.GetDesktopStreamParams{TTLSeconds: meadow.Ptr(900), ViewOnly: meadow.Ptr(true)})
```

`URL`, `Ticket`, and non-proxy `WebsocketURL` are bearer credentials: anyone who holds them can use the desktop until `ExpiresAt`, with no Meadow key. `fmt` prints `URL`, `WebsocketURL`, and `Ticket` hidden. It is behind the `desktop-stream` feature flag; while that is off for your account the call returns a `*meadow.FeatureDisabledError`.

### Feature flags, always-on machines and network use

`client.Keys.GetCurrent` returns the key's `AccountID` and `Features`, a map of every feature flag and whether it is on for the key's account and project. A call that needs a flag that is off returns a `*meadow.FeatureDisabledError` (see [Errors](#errors)).

`Capabilities: &[]string{"always_on"}`, with `TimeoutSeconds` left out, asks for a machine with no end time. A project allows them with `MaxAlwaysOnMachines`. The machine reports `AlwaysOn`, `AlwaysOnWindow` (what Meadow holds and has charged) and `StatusReason` when Meadow paused it.

A machine read has `NetworkUsage` (bytes sent and received, and `EgressCap` once it reached its cap) and `Cost.EgressCost`. `MaxEgressGb` on a key or a project caps the data a machine may send when the `sandbox-egress-cap` feature flag is on and the provider configuration measures network use. Periodic counter checks can allow brief overage. On an update, `meadow.Null[float64]()` removes the cap. `client.Providers.List` gives each provider's `Egress` price, and the usage report counts egress per provider.

### Networks, egress secrets and machine secrets

`client.Networks` makes a private network on one provider, and a create joins it with `PrivateNetworkID`. `client.EgressSecrets.Put` stores a header value, such as `Bearer <token>`, with the hosts it may go to. A create names it in `EgressSecrets`, and the provider adds the header to the machine's HTTPS requests to those hosts, so the machine never holds the value. Meadow never returns it, and `fmt` prints `Value` on `meadow.EgressSecretPut` hidden.

`client.MachineSecrets` (`List`, `Put`, `Delete`) needs the `admin` scope and stores project secrets that Meadow writes into machines as environment variables (`meadow.MachineSecretKindEnv`) or mode 0600 files under `$HOME` (`meadow.MachineSecretKindFile`). Pass secret names in `MachineSecrets` on `meadow.MachineCreate`, or attach one to a running machine with `machine.AttachMachineSecret` (`client.Machines.AttachMachineSecret`). Using a machine secret from an API key requires the `machines` and `machine_secrets` scopes (`meadow.KeyCreateScopesMachineSecrets`) and `KeysMayUse: meadow.Ptr(true)` on the secret. Meadow never returns a stored value, and `fmt` prints `Value` on `meadow.MachineSecretPut` hidden.

### Key spend limits

A key has three spend caps that share one reset period. `Limit` caps all of its spend. `ModelLimit` caps model calls only, and `MachineLimit` caps machines only. A call must fit both `Limit` and its own cap. A read returns how much of each is left in `ModelLimitRemaining` and `MachineLimitRemaining`:

```go
key, err := client.Keys.Create(ctx, meadow.KeyCreate{
	ProjectID:    projectID,
	ModelLimit:   meadow.NullableValue(20.0),
	MachineLimit: meadow.NullableValue(50.0),
})
```

### Agent sign-ins

`client.AgentCredentials` stores your user-level coding agent sign-ins, so a create with `Agent` starts the machine signed in. Meadow never returns a stored sign-in; `List` shows the last four characters of each. An empty name acts on the sign-in named `default`, `Rename` renames a stored sign-in in place, and `client.UserAgentLogins` runs interactive sign-ins without a running machine:

```go
// The token that `claude setup-token` prints.
_, err := client.AgentCredentials.Put(ctx, meadow.AgentClaudeCode, "experts", token)
machine, err := client.Machines.Create(ctx, meadow.MachineCreate{
	Agent:       meadow.Ptr(meadow.MachineCreateAgentClaudeCode),
	AgentSignIn: meadow.Ptr("experts"),
}, nil)
```

`Delete(ctx, agent, name)` removes one. Use `client.AgentProfiles` to save personal multi-harness profiles (`Profile` on `meadow.MachineCreate`) and `client.UserAPIKeys` to store personal model provider API keys.

`Agents` on `meadow.MachineCreate` starts a machine with one to three agents signed in side by side, in place of `Agent` and `AgentSignIn`. `machine.AttachAgentSignIn` adds a stored sign-in to a machine that is already running:

```go
machine, err := client.Machines.Create(ctx, meadow.MachineCreate{
	Agents: &[]meadow.MachineAgentSpec{{Agent: meadow.AgentCodex}, {Agent: meadow.AgentClaudeCode, SignIn: meadow.Ptr("experts")}},
}, nil)
if err != nil {
	return err
}
if err := machine.WaitRunning(ctx, nil); err != nil {
	return err
}
err = machine.AttachAgentSignIn(ctx, meadow.AttachMachineAgentSignInRequest{Agent: meadow.AgentAntigravity})
```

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

`UpdateKey` changes a key's name, position, models or `Disabled` and keeps its credential. `VerifyKey` checks it with the provider again, and `DeleteKey` removes it. A `daytona` or `modal` key with machines still on it is not deleted: the call returns 409 `provider_key_in_use`, so disable it with `UpdateKey` until they end. In project routing, a `meadow.ProviderRef` names a provider (`"anthropic"`) or one of its keys (`"anthropic:batch"`).

These methods act on the keys of the project in context: the API key's own project, or for a session token the project in the `x-meadow-project` header. A session token must send that header on every provider key method but `List`, with `meadow.WithHeader("x-meadow-project", projectID)` on the call or `meadow.WithDefaultHeader` on the client. A key cannot move between projects. To use a credential in another project, store it there with `SetKey`.

`ListModalEnvironments` asks Modal which environments a Modal token can see, so you can pick the `environment` of a `modal` key before you store it. Meadow stores nothing, and the token is hidden when the request prints.

### Lists

`List` returns the first page, for machines, images, keys, usage records and the audit log. `page.All(ctx)` yields every item and fetches the next pages as it goes:

```go
page, err := client.Machines.List(ctx, &meadow.ListMachinesParams{Status: meadow.Ptr(meadow.MachineStatusRunning)})
if err != nil {
	return err
}
for machine, err := range page.All(ctx) {
	if err != nil {
		return err
	}
	fmt.Println(machine.ID)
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

`page.Data`, `page.HasMore` and `page.NextCursor` hold one page. Each machine of a page is a `*meadow.Machine` handle, as `Get` returns, so `machine.Exec` and `machine.Delete` work on it. Projects, provider keys, members, invites and project members come in one list and return a slice.

### People and sign-in

The people operations act for a signed-in person, so they need that person's session token instead of an API key. Pass it with `meadow.WithSessionToken`:

```go
client, err := meadow.NewClient(meadow.WithSessionToken(sessionToken))
me, err := client.Me.Get(ctx)
```

- Session token only: `Members.List`, `Members.Update`, `Members.Remove`, `Invites.List`, `Invites.Create`, `Invites.Revoke`, `Invites.Resend`, `Invites.Accept`, `Me.Get`, `Me.GetPreferences` and `Me.SetPreferences`. An API key gets 403 `scope_missing`.
- No key at all: `Usage.GetPricing`, `Invites.GetLink` and `AccessRequests.Create`. The client still needs a credential to start, and it sends none on these calls.
- Every other method takes an API key or a session token. The project member methods, `ProviderKeys.Verify` and the named-key methods (`SetKey`, `UpdateKey`, `DeleteKey`, `VerifyKey`, `Reorder`) need the `admin` scope, or a person who is an owner or admin.

A client has one credential: `NewClient` returns an error when it gets both `WithAPIKey` and `WithSessionToken`, and with a session token it does not read `MEADOW_API_KEY`. The session token is hidden in printing and in errors the same way as the key. The server refuses `Idempotency-Key` on a session (400 `header_invalid`), so a client with a session token sends no automatic one: a key you pass with `WithIdempotencyKey` is still sent as given, and a machine create with no key is sent once on a 5xx or a lost connection. Person sign-in is a server setting: a server that has it off refuses a session token as an unknown key.

### Model calls

Point the official SDKs at Meadow and use your Meadow key. The OpenAI SDK adds `/chat/completions` to its base URL, so its base URL ends in `/v1`. The Anthropic SDK adds `/v1/messages`, so its base URL has no `/v1`.

```go
import (
	"github.com/anthropics/anthropic-sdk-go"
	anthropicoption "github.com/anthropics/anthropic-sdk-go/option"
	"github.com/openai/openai-go/v3"
	openaioption "github.com/openai/openai-go/v3/option"
)

key := os.Getenv("MEADOW_API_KEY")
openaiClient := openai.NewClient(
	openaioption.WithBaseURL("https://api.usemeadow.ai/v1"),
	openaioption.WithAPIKey(key),
)
anthropicClient := anthropic.NewClient(
	anthropicoption.WithBaseURL("https://api.usemeadow.ai"), // no /v1
	anthropicoption.WithAPIKey(key),
)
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
| `WithIdempotencyKey(key)` | Sets the `Idempotency-Key` header. Send a create again with the same key after an error, and the server makes no second key, project, image, machine or background command. |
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

On `Machines.Create`, `Machines.CreateBatch`, `Machines.Snapshot`, `Volumes.Create` and `Images.Create`, `IdempotencyKey` in the params wins when both are set. A create with neither gets a random key, the same across its retries.

## Errors

An error from the API is a `*meadow.Error` with `StatusCode`, `Type`, `Code`, `Param`, `Message`, `RequestID`, `Attempts`, `Details` and the response `Header`:

```go
var apiErr *meadow.Error
if errors.As(err, &apiErr) && apiErr.Code == "machine_not_running" {
	// the machine ended; create a new one
}
```

`Message` is the server's message alone. `err.Error()` gives the status, the error code, the message and the request id, the same text as the Python and Node SDKs:

```text
404 machine_not_found: no such machine (request_id: req_123)
```

A missing code leaves only the status (`409: machine is not running`), and a missing request id leaves out the parenthesis. When the error has a `details` object, such as the providers a create left out with `no_eligible_provider`, `Details` holds it and the text adds it before the request id:

```text
400 no_eligible_provider: no provider in the route can serve this request: daytona (...) details: {"excluded":[{"detail":"...","provider":"daytona","reason":"isolation","requirement":"isolation"}]} (request_id: req_123)
```

A 403 `feature_disabled` is a `*meadow.FeatureDisabledError`, whose `Feature` names the flag that is off, such as `provider-blaxel`. It wraps the `*meadow.Error`, so `errors.As` to `*meadow.Error` and `IsPermissionDenied` still match:

```go
var off *meadow.FeatureDisabledError
if errors.As(err, &off) {
	fmt.Println("turned off for this account:", off.Feature)
}
```

```text
meadow: feature provider-blaxel is turned off: 403 feature_disabled: The Blaxel machine provider is turned off for this account or project (feature provider-blaxel) details: {"feature":"provider-blaxel"} (request_id: req_123)
```

A machine that fails to start is a `*meadow.MachineFailedError`, not a `*meadow.Error`: the create was accepted, and the machine ended as `failed`. `Machines.Create` returns it when the answer holds a failed machine (with `Wait`), `WaitRunning` when the machine it waits on fails, and `CreateBatch` when any copy failed. It has `MachineID`, `Code` (the `failure_reason`), `SpendCode` (when a spend check left a macOS machine with no Mac), `RequestID` (the `x-request-id` of the answer that showed the failure), `Attempts`, and for a batch `Failed` and `StartedIDs`. It hides what the create sent, such as `Env` values, in its text and fields:

```go
var failed *meadow.MachineFailedError
if errors.As(err, &failed) {
	fmt.Println(failed.Code, failed.RequestID) // image_pull_failed req_...
}
```

```text
meadow: machine mch_123 failed: image_pull_failed (request id req_456): daytona: <what the provider said>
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
- A 5xx or a lost connection is retried for calls that are safe to repeat. A call that ran past its deadline is not retried, because one deadline covers every try. These are sent once: running a command, writing stdin, a desktop input, attaching a machine secret, creating a project, creating an image, minting a key, rotating a key, a project update that rotates the webhook secret, creating or accepting an invite, and asking for access.
- A 503 `server_restarting` or `database_unavailable` with `x-should-retry: true` is retried for every call.
- A connection that could not be opened is retried for every call.

Machine, snapshot, volume and image creates carry one `Idempotency-Key` across their retries, so a retry cannot start a second machine. An image create is still sent once on a 5xx, because the server does not save a failed create for replay: list the images before you create it again. To send a create again yourself, pass the same `meadow.WithIdempotencyKey`.

## Timeouts

One deadline covers a whole call: every try, the waits between retries, and the read of the last byte of the response. It is 60 seconds by default (`meadow.WithTimeout`), and `meadow.WithRequestTimeout` changes it for one call. A blocking command gets its own `TimeoutSeconds` (600 by default) plus 30 seconds, and a machine, snapshot or image create with `Wait` gets its `WaitTimeoutSeconds` plus 30 seconds. `Images.CreateBuildContext` gets 10 minutes, unless `WithTimeout` or `WithRequestTimeout` sets a deadline.

Two calls stream, and work differently:

- `ExecStream` has no deadline of the SDK's own. The command's `TimeoutSeconds` ends it, and the context or `Close` ends it sooner.
- `DownloadFile` uses the timeout as the most time to wait for the answer, and then as the most time one `Read` of the file may wait. A large file takes as long as it keeps arriving, and time you spend between reads does not count. A stall longer than the timeout returns a `*meadow.TimeoutError` from `Read`. Bound the whole download with the context.

The context ends any call sooner.

## Security

- Redirects are never followed. A 3xx answer is returned as a `*meadow.Error` that names the status and only `scheme://host[:port]` of the place it pointed to, or "an unreadable location" for a `Location` that is empty, does not parse, or is not http or https. The message goes through the same sanitizer as the error fields. Your key and request bodies never reach another address. A client you pass with `meadow.WithHTTPClient` is copied with a `CheckRedirect` that refuses redirects, and its transport is wrapped so `net/http` never reads `Location`. The raw value stays in `Error.Header` as `Meadow-Sdk-Original-Location`.
- A base URL that is refused is never repeated in the error, which says only what is wrong.
- Printing never shows a secret. `%v`, `%+v`, `%#v`, `String` and `encoding/json` on a `meadow.Client` show only the scheme, host and port of the base URL, never its path, and leave out the key. `BaseURL()` returns the full value. A `*meadow.ExecStream` prints its state only, and the reader `DownloadFile` returns prints its limits only. Every value a public function returns, except the `Option` values of the `With` functions, has a `Format` that prints no key, by value or by pointer: the services, pages, machine handles, streams and the download reader included. No value you receive holds the key: only the client does. Every error type (`*meadow.Error`, `*meadow.ConnectionError`, `*meadow.TimeoutError`, `*meadow.StreamError`, `*meadow.MachineFailedError`, `*meadow.FeatureDisabledError`) prints and marshals only sanitized text, by value or by pointer, and every string of `Error.Attempts` and `Error.Details` is sanitized. These fields print `[redacted]`:
  - Auth and access: `Secret` on `meadow.CreatedKey` and `meadow.RotatedKey`, `WebhookSecret` on `meadow.Project`, `Username` and `PrivateKey` on `meadow.SSHAccess` (on some providers the username is the credential), `URL` and `Headers` on `meadow.PortAccess`, and `URL`, `WebsocketURL`, and `Ticket` on `meadow.DesktopStream`.
  - Stored credentials: `Credentials` on `meadow.ProviderKeyWrite`, `meadow.NamedProviderKeyWrite`, and `meadow.UserAPIKeyPut` (plus `meadow.UserAPIKeyCredentials` and `meadow.UserAPIKeyObject`), `Value` on `meadow.EgressSecretPut` and `meadow.MachineSecretPut`, `Credential` on `meadow.AgentCredentialPut`, and `TokenID` and `TokenSecret` on `meadow.ModalEnvironmentsRequest`.
  - Machine inputs and code outputs: `Env` on `meadow.MachineCreate` and `meadow.ExecRequest`, `Env.Set` on `meadow.MachineUpdate`, registry passwords and cloud keys, Daytona `outbound_proxy_url` and E2B `mcp` entries on `meadow.MachineCreate` and `meadow.MachineRouting`, `Results` and `Error` on `meadow.CodeRunResult` (plus all fields of `meadow.CodeError` and output payloads of `meadow.CodeResult`), and `Details.Values` on `meadow.AuditLog`.
  - Lengths only: `Stdout` and `Stderr` on `meadow.ExecResult`, `meadow.Exec`, and `meadow.CodeRunResult`, `Data` on `meadow.ExecEvent`, `Message` on `meadow.MachineLogEntry`, and `Text` on `meadow.DesktopInput`.
  `encoding/json` still writes the real values, so a response holds its secret: do not log its JSON.
- Error fields are sanitized. `Type`, `Code`, `Param`, `Message` and `RequestID` hold only what the server sent as a string. First, values the request sent become `[redacted]`: header values (except `Accept`, `Content-Type`, and `User-Agent`), query values, and JSON request body strings of 8 characters or more. Strings of 4 or more characters are also redacted under credential fields (`credentials`, `credential`, `password`, `env`, `secret`, `private_key`, `webhook_secret`, `token`, `token_id`, `token_secret`, `api_key`, `value`, `aws_secret_access_key`, `gcp_service_account_json`, `outbound_proxy_url`, `mcp`). A `*meadow.MachineFailedError` hides the strings of the create's body the same way. An error event of an `ExecStream` is sanitized the same way with the values of its `ExecRequest`. Then your key and anything shaped like a credential become `[redacted]`. Control characters are escaped as `\uXXXX`, and the result is cut to 500 characters for `Message` and 128 for the others. Matching is on exact text: a secret the request did not send, such as a provider key the server already holds, is hidden only when it has a known credential shape, and the bytes of an upload or a build context are not matched. `Error.Body` and `Error.Header` are raw and unsanitized: `fmt` and `encoding/json` leave them out.
- Ids are checked before a request. An id in a URL must be 1 to 256 characters of letters, digits, `.`, `_`, `:` and `-`, and not `.` or `..`. A port must be 1 to 65535. Anything else returns an error wrapping `meadow.ErrInvalidParam` with no request sent. The error names the parameter, never its value, and a failed `WaitRunning` says "the machine" without its id.
- Streams are bounded. A line over 1 MiB or an event over 4 MiB ends an `ExecStream` with a `*meadow.StreamError` and closes the connection. An error answer is read up to 1 MiB. An `exit` event must carry an `exit_code` that is an integer from 0 to 255: anything else ends the stream with a `*meadow.StreamError`, because the command's outcome is unknown. `Close`, or cancelling the context, ends the request.
- Responses are bounded. A JSON response is read up to 32 MiB, counted after decompression (`meadow.WithMaxResponseBytes`). `DownloadFile` streams the file to you without holding it in memory, `DownloadFileBytes` reads it into memory, and both stop at 2 GiB (`meadow.WithMaxDownloadBytes`). Past either limit the call returns an error wrapping `meadow.ErrResponseTooLarge` and closes the connection. `WithMaxResponseBytes` takes 1 byte to 1 GiB and `WithMaxDownloadBytes` 1 byte to 1 TiB (`meadow.MaxResponseBytesLimit`, `meadow.MaxDownloadBytesLimit`); a value outside makes `NewClient` return an error. A call with no response body (such as `Keys.Revoke`) still reads the body within the limit, and a read that fails or runs past the deadline is returned as an error. A read that fails during a download is a `*meadow.ConnectionError` or `*meadow.TimeoutError`. A `Close` of a download or a stream that fails returns the error that stopped it, when there was one, and otherwise a `*meadow.ConnectionError`.
- `Retry-After` must be a finite number of seconds that is not negative, or an HTTP date. A value above 60 seconds is returned as the error.

## Supported Go versions

This module supports the two newest Go releases, as the Go project does: Go 1.26 and Go 1.27 today. CI tests Go 1.26.0, the lowest version `go.mod` declares, and the newest Go 1.27. Dropping a Go version is a minor release before 1.0.

## Versioning

The module follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html). A version is a git tag such as `v0.1.0`. Before 1.0.0 a minor version can break the API, and [CHANGELOG.md](CHANGELOG.md) says how. From 1.0.0 only a major version can.

## Examples

`examples/quickstart`, `examples/stream` and `examples/pagination` run against a live Meadow:

```bash
MEADOW_API_KEY=mdw_... go run ./examples/stream
```

## Contributing

[CONTRIBUTING.md](CONTRIBUTING.md) explains how to regenerate the code, take a new API spec and run the tests. Report a security problem as [SECURITY.md](SECURITY.md) says.

## Licence

Apache-2.0. See [LICENSE](LICENSE). The generated code and the dependencies are listed with their licences in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
