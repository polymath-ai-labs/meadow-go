# Meadow Go SDK

The Go SDK for the [Meadow](https://docs.usemeadow.ai) API: sandboxes, images, projects, keys, provider keys, usage, budgets and the audit log.

Preview, version 0.1.0. No version is tagged yet. The API it calls is in private beta. The full API reference is at [docs.usemeadow.ai](https://docs.usemeadow.ai).

Model calls are not in this SDK. Meadow serves the OpenAI Chat Completions, OpenAI Responses and Anthropic Messages formats, so keep the official OpenAI and Anthropic Go SDKs for those and pass your Meadow key (see [Model calls](#model-calls)).

## Install

Needs Go 1.26 or newer.

The module is not on a public registry yet: no version is tagged, so the Go module proxy and pkg.go.dev list no release. Install it from GitHub at a branch or a commit.

While this repository is private, Go must fetch it directly from GitHub with your own git credentials, and must not ask the public checksum database about it. Set this once, first:

```bash
go env -w GOPRIVATE='github.com/polymath-ai-labs/*'
```

Then add the module:

```bash
go get github.com/polymath-ai-labs/meadow-go@main
```

Go fetches over HTTPS, so git needs a credential for github.com, such as the one `gh auth setup-git` stores. If you use SSH keys instead, add `git config --global url."git@github.com:".insteadOf "https://github.com/"`.

`GOPRIVATE` stops being needed once the repository is public. Pin a commit for a build you can repeat: `go get github.com/polymath-ai-labs/meadow-go@<commit>`. Once `v0.1.0` is tagged this becomes `go get github.com/polymath-ai-labs/meadow-go@v0.1.0`.

## Set your key

```bash
export MEADOW_API_KEY="mdw_..."
```

`MEADOW_BASE_URL` is optional. Without it the client calls `https://api.usemeadow.ai`. `meadow.WithAPIKey` and `meadow.WithBaseURL` set both in code.

The account needs a stored key for a sandbox vendor (Daytona or Modal) before it can create a sandbox. See the Quickstart in the [Meadow docs](https://docs.usemeadow.ai), step 2.

## Quickstart

Create a sandbox, run a command, copy a file in and out, then delete the sandbox. In a new folder, with `GOPRIVATE` set as in [Install](#install) while the repository is private:

```bash
go mod init example.com/hello
go get github.com/polymath-ai-labs/meadow-go@main
```

Save this as `main.go` and run `go run .`:

```go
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
		Resources:      &meadow.Resources{CPU: meadow.Ptr(float32(1)), MemoryMb: meadow.Ptr(1024)},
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
| `Sandboxes` | `Create`, `Get`, `List`, `Update`, `Delete`, `Exec`, `ExecStream`, `ExecBackground`, `GetExec`, `KillExec`, `WriteStdin`, `GetPort`, `CreateSSHAccess`, `UploadFile`, `DownloadFile`, `WaitRunning` |
| `Images` | `Create`, `Get`, `List`, `Delete`, `CreateBuildContext` |
| `Projects` | `Create`, `Get`, `List`, `Update`, `Delete` |
| `Keys` | `Create`, `Get`, `GetCurrent`, `List`, `Update`, `Rotate`, `Revoke` |
| `ProviderKeys` | `List`, `Put`, `Delete` |
| `Usage` | `Get`, `ListRequests` |
| `Budgets` | `Get`, `Put`, `Delete` for the account, `GetProject`, `PutProject`, `DeleteProject` for a project |
| `AuditLogs` | `List` |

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

`ExecBackground` starts a command and returns at once. Read its output with `client.Sandboxes.GetExec`, send input with `WriteStdin` and stop it with `KillExec`.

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

`page.Data`, `page.HasMore`, `page.NextCursor` and `page.NextPage(ctx)` read one page at a time. Projects and provider keys come in one list and return a slice.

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

## Not covered yet

These API operations have no method in this SDK yet. Call them with any HTTP client and your key, as the [API reference](https://docs.usemeadow.ai) shows.

| Operation | Method and path |
| --- | --- |
| `routeSandbox` (route preview) | `POST /v1/sandboxes/route` |
| `verifyProviderKey` | `POST /v1/provider-keys/{provider}/verify` |
| `getPricing` | `GET /v1/pricing` |
| `getRetention` | `GET /v1/retention` |
| `listProjectMembers` | `GET /v1/projects/{project_id}/members` |
| `addProjectMember` | `PUT /v1/projects/{project_id}/members/{user_id}` |
| `removeProjectMember` | `DELETE /v1/projects/{project_id}/members/{user_id}` |
| `getMe` | `GET /v1/me` |
| `getMyPreferences` | `GET /v1/me/preferences` |
| `putMyPreferences` | `PUT /v1/me/preferences` |
| `listMembers` | `GET /v1/members` |
| `updateMember` | `PATCH /v1/members/{user_id}` |
| `removeMember` | `DELETE /v1/members/{user_id}` |
| `listInvites` | `GET /v1/invites` |
| `createInvite` | `POST /v1/invites` |
| `revokeInvite` | `DELETE /v1/invites/{invite_id}` |
| `acceptInvite` | `POST /v1/invites/{invite_id}/accept` |
| `getInviteLink` | `GET /v1/invite-links/{token}` |
| `createAccessRequest` | `POST /v1/access-requests` |

## Configuration

`meadow.NewClient` takes options:

| Option | Default | What it sets |
| --- | --- | --- |
| `WithAPIKey(key)` | `MEADOW_API_KEY` | The key. Required. |
| `WithBaseURL(url)` | `MEADOW_BASE_URL`, else `https://api.usemeadow.ai` | The address of the API, with no `/v1`. |
| `WithAllowInsecureHTTP()` | off | Allows `http` on a host that is not loopback. The key then travels in clear text. |
| `WithHTTPClient(hc)` | a new `http.Client` | The HTTP client. Its transport, timeout and cookie jar are kept; redirects are refused. |
| `WithMaxRetries(n)` | 2 | Retries after the first try. 0 turns them off. |
| `WithTimeout(d)` | 60 seconds | The deadline of a call. See [Timeouts](#timeouts). |
| `WithMaxResponseBytes(n)` | 32 MiB | The largest JSON response read. |
| `WithMaxDownloadBytes(n)` | 2 GiB | The largest file `DownloadFile` reads. |

A custom base URL receives your key: set it only to a host you trust. The base URL must use `https`. `http` is accepted only for `localhost`, `127.0.0.0/8` and `::1`, or with `meadow.WithAllowInsecureHTTP()`. A base URL with user info, a query or a fragment is refused, and `MEADOW_BASE_URL` goes through the same check. A base URL with a path, such as `https://gateway.example/meadow`, keeps it: calls go to `https://gateway.example/meadow/v1/...`.

### Options for one call

Every method takes `meadow.RequestOption` values after its own arguments:

| Option | What it does |
| --- | --- |
| `WithIdempotencyKey(key)` | Sets the `Idempotency-Key` header. Send a create again with the same key after an error, and the server makes no second key, project, image, sandbox or background command. |
| `WithHeader(name, value)` | Adds a header. It cannot set `Authorization`. |
| `WithRequestTimeout(d)` | Replaces the call's deadline. 0 or less leaves only the context. |
| `WithRequestMaxRetries(n)` | Replaces `WithMaxRetries` for the call. |
| `WithRequestID(&id)` | Stores the `x-request-id` of the call's last response, on a success or an error. |

```go
var requestID string
key, err := client.Keys.Create(ctx, meadow.KeyCreate{ProjectID: projectID},
	meadow.WithIdempotencyKey(idempotencyKey), meadow.WithRequestID(&requestID))
```

On `Sandboxes.Create` and `Images.Create`, `IdempotencyKey` in the params wins when both are set. A create with neither gets a random key, the same across its retries.

## Errors

An error from the API is a `*meadow.Error` with `StatusCode`, `Type`, `Code`, `Param`, `Message`, `RequestID`, `Attempts` and the response `Header`:

```go
var apiErr *meadow.Error
if errors.As(err, &apiErr) && apiErr.Code == "sandbox_not_running" {
	// the sandbox ended; create a new one
}
```

`err.Error()` gives the status, the error code, the message and the request id, the same text as the Python and Node SDKs:

```text
404 sandbox_not_found: no such sandbox (request_id: req_123)
```

A missing code leaves only the status (`409: sandbox is not running`), and a missing request id leaves out the parenthesis.

`meadow.IsNotFound(err)`, `IsConflict`, `IsRateLimited`, `IsPermissionDenied`, `IsAuthentication`, `IsBadRequest`, `IsUnprocessable` and `IsInternalServer` test the status. No response at all is a `*meadow.ConnectionError`, and a call that ran past its deadline is a `*meadow.TimeoutError`. When your own context ends the call, the error is the context's error. The message of a connection or timeout error is fixed: "connection failed" when no connection opened, "connection reset" when it was lost, "closing the connection failed" for a failed `Close`, and "request timed out". It never includes the cause, which a custom transport or a proxy can fill with a header or a key. `errors.Is` and `errors.As` still reach the raw cause through `Unwrap` and the `Err` field: do not log `Err` where a credential must not appear.

Quote the request id when you report a problem: `RequestID` on an error, and `meadow.WithRequestID(&id)` for a call that succeeded.

## Retries

A call is sent at most 3 times: the first try and 2 retries. `meadow.WithMaxRetries(n)` changes that for the client and `meadow.WithRequestMaxRetries(n)` for one call.

- A 429 is retried for every call, after the seconds in `retry-after`, or with exponential backoff and jitter when there is none. A `retry-after` above 60 seconds is returned as the error.
- A 5xx or a lost connection is retried for calls that are safe to repeat. A call that ran past its deadline is not retried, because one deadline covers every try. These are sent once: running a command, writing stdin, creating a project, creating an image, minting a key, and a project update that rotates the webhook secret.
- A 503 `server_restarting` or `database_unavailable` with `x-should-retry: true` is retried for every call.
- A connection that could not be opened is retried for every call.

Sandbox and image creates and key rotations carry one `Idempotency-Key` across their retries, so a retry cannot start a second sandbox. A retried rotation gives the key one more new secret; the old secret stays as the first try left it. An image create is still sent once on a 5xx, because the server does not save a failed create for replay: list the images before you create it again. To send a create again yourself, pass the same `meadow.WithIdempotencyKey`.

## Timeouts

One deadline covers a whole call: every try, the waits between retries, and the read of the last byte of the response. It is 60 seconds by default (`meadow.WithTimeout`), and `meadow.WithRequestTimeout` changes it for one call. A blocking command gets its own `TimeoutSeconds` plus 30 seconds, and a create with `Wait` gets its `WaitTimeoutSeconds` plus 30 seconds.

Two calls stream, and work differently:

- `ExecStream` has no deadline of the SDK's own. The command's `TimeoutSeconds` ends it, and the context or `Close` ends it sooner.
- `DownloadFile` uses the timeout as the most time to wait for the answer, and then as the most time one `Read` of the file may wait. A large file takes as long as it keeps arriving, and time you spend between reads does not count. A stall longer than the timeout returns a `*meadow.TimeoutError` from `Read`. Bound the whole download with the context.

The context ends any call sooner.

## Security

- Redirects are never followed. A 3xx answer is returned as a `*meadow.Error` that names the status and only `scheme://host[:port]` of the place it pointed to, or "an unreadable location" for a `Location` that is empty, does not parse, or is not http or https. The message goes through the same sanitizer as the error fields. Your key and request bodies never reach another address. A client you pass with `meadow.WithHTTPClient` is copied with a `CheckRedirect` that refuses redirects, and its transport is wrapped so `net/http` never reads `Location`. The raw value stays in `Error.Header` as `Meadow-Sdk-Original-Location`.
- A base URL that is refused is never repeated in the error, which says only what is wrong.
- Printing never shows a secret. `%v`, `%+v`, `%#v`, `String` and `encoding/json` on a `meadow.Client` show only the scheme, host and port of the base URL, never its path, and leave out the key. `BaseURL()` returns the full value. A `*meadow.ExecStream` prints its state only, and the reader `DownloadFile` returns prints its limits only. Every value a public function returns, except the `Option` values of the `With` functions, has a `Format` that prints no key, by value or by pointer: the services, pages, sandbox handles, streams and the download reader included. No value you receive holds the key: only the client does. Every error type (`*meadow.Error`, `*meadow.ConnectionError`, `*meadow.TimeoutError`, `*meadow.StreamError`) prints and marshals only sanitized text, by value or by pointer, and every string of `Error.Attempts` is sanitized. These fields print `[redacted]`: `Secret` on `meadow.CreatedKey`, `WebhookSecret` on `meadow.Project`, `Username` and `PrivateKey` on `meadow.SSHAccess` (on some vendors the username is the credential), `URL` and `Headers` on `meadow.PortAccess`, the values of `Credentials` on `meadow.ProviderKeyWrite`, the values of `Env` on `meadow.SandboxCreate` and `meadow.ExecRequest`, registry passwords, and the values in `Details.Values` on `meadow.AuditLog`. Command output (`Stdout` and `Stderr` on `meadow.ExecResult` and `meadow.Exec`, `Data` on `meadow.ExecEvent`) prints as its length. `encoding/json` still writes the real values, so a response holds its secret: do not log its JSON.
- Error fields are sanitized. `Type`, `Code`, `Param`, `Message` and `RequestID` hold only what the server sent as a string. First, every value the request sent becomes `[redacted]`: its header values (except `Accept`, `Content-Type` and `User-Agent`), its query values, and every string of a JSON request body of 8 characters or more, or of 4 or more under a credential field (`credentials`, `password`, `env`, `secret`, `private_key`, `webhook_secret`, `token`, `api_key`). An error event of an `ExecStream` is sanitized the same way with the values of its `ExecRequest`. Then your key and anything shaped like a credential become `[redacted]`. Control characters are escaped as `\uXXXX`, and the result is cut to 500 characters for `Message` and 128 for the others. Matching is on exact text: a secret the request did not send, such as a vendor key the server already holds, is hidden only when it has a known credential shape, and the bytes of an upload or a build context are not matched. `Error.Body` and `Error.Header` are raw and unsanitized: `fmt` and `encoding/json` leave them out.
- Ids are checked before a request. An id in a URL must be 1 to 256 characters of letters, digits, `.`, `_`, `:` and `-`, and not `.` or `..`. A port must be 1 to 65535. Anything else returns an error wrapping `meadow.ErrInvalidParam` with no request sent. The error names the parameter, never its value, and a failed `WaitRunning` says "the sandbox" without its id.
- Streams are bounded. A line over 1 MiB or an event over 4 MiB ends an `ExecStream` with a `*meadow.StreamError` and closes the connection. An error answer is read up to 1 MiB. An `exit` event must carry an `exit_code` that is an integer from 0 to 255: anything else ends the stream with a `*meadow.StreamError`, because the command's outcome is unknown. `Close`, or cancelling the context, ends the request.
- Responses are bounded. A JSON response is read up to 32 MiB, counted after decompression (`meadow.WithMaxResponseBytes`). `DownloadFile` streams the file to you without holding it in memory, and stops at 2 GiB (`meadow.WithMaxDownloadBytes`). Past either limit the call returns an error wrapping `meadow.ErrResponseTooLarge` and closes the connection. `WithMaxResponseBytes` takes 1 byte to 1 GiB and `WithMaxDownloadBytes` 1 byte to 1 TiB (`meadow.MaxResponseBytesLimit`, `meadow.MaxDownloadBytesLimit`); a value outside makes `NewClient` return an error. A call with no response body (such as `Keys.Revoke`) still reads the body within the limit, and a read that fails or runs past the deadline is returned as an error. A read that fails during a download is a `*meadow.ConnectionError` or `*meadow.TimeoutError`. A `Close` of a download or a stream that fails returns the error that stopped it, when there was one, and otherwise a `*meadow.ConnectionError`.
- `Retry-After` must be a finite number of seconds that is not negative, or an HTTP date. A value above 60 seconds is returned as the error.
- A base URL with a path, such as `https://gateway.example/meadow`, keeps it: calls go to `https://gateway.example/meadow/v1/...`.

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
