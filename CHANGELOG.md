# Changelog

All notable changes to this module are listed here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the module follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html). Before 1.0.0 a minor version can break the API.

## [Unreleased]

Changes as of 2026-11-29. They become 0.1.0, the first release, when it is tagged.

### Added

- A client for the Meadow operations on sandboxes, commands, files, ports, SSH, images, build contexts, projects, keys (with rotation), provider keys, usage, budgets and the audit log. The operations under "Not covered yet" in the README (members, invites, preferences, pricing, retention, route preview and provider key verify) have generated types only, with no method yet.
- Types generated from the Meadow OpenAPI file with oapi-codegen.
- Retries with backoff that follow `retry-after` and `x-should-retry`, an `Idempotency-Key` reused across the retries of a create, and one deadline per call.
- `*meadow.Error` with the fields of Meadow's error envelope.
- Cursor pages with `Page.All`, a `Sandbox` handle that `Close` deletes, and `ExecStream` for output as it is written.
- Redirects are refused, the base URL must be https (or a loopback http host) and keeps its path, and secrets print as `[redacted]` in `fmt` output and error messages.
- Ids are checked before a request, exec streams are bounded and end their request on `Close` or a cancelled context, and an image create or a webhook secret rotation is sent once on a 5xx.
- `THIRD_PARTY_NOTICES.md` with the generator's licence and the dependencies' licences.
- JSON responses are read up to 32 MiB (`WithMaxResponseBytes`) and downloads up to 2 GiB (`WithMaxDownloadBytes`). The deadline of a call covers the whole response. An exit event needs an integer exit code from 0 to 255. Transport errors and refused base URLs print no raw text.
- The client prints only the origin of its base URL, errors never repeat an id, every error type marshals safely, a body with no content is drained within the limit with its errors returned, and size options outside their range are an error from `NewClient`.
- Every value a public function returns, except an `Option`, has a `Format` that prints no key, and only the client holds the key. Transport errors print a fixed message by kind. A server error or a stream error event hides every value its request sent before the key and the credential shapes. A failed `Close` of a download or a stream returns an SDK error and never replaces the error that came first.
- `UsageRequest.CallFormat` holds the `format` field of a usage record (a field named `Format` would block the type's `Format` method).
- A test checks that every example in `openapi.yaml` is synthetic.
- `meadow.Nullable[T]`, with `meadow.Null[T]()` and `meadow.NullableValue(v)`, for optional fields of request types that the API also accepts as null. A field left as its zero value is not sent, so an update changes only what you set.
- Options for one call on every method: `WithIdempotencyKey`, `WithHeader`, `WithRequestTimeout`, `WithRequestMaxRetries` and `WithRequestID`, which gives the request id of a call that succeeded.
- `scripts/update-spec` (`make update-spec`) takes a new API spec and regenerates. `openapi.yaml` names the API commit it came from. `go generate .` and `make generate` regenerate.
- `CONTRIBUTING.md` and `SECURITY.md`.

### Changed since the preview copy

- Generated from the current API spec, which no longer has the sandbox cost estimate fields.
- Optional nullable fields of request types are `meadow.Nullable[T]` instead of pointers. Response types keep plain pointers: nil is null or left out.
- `WithTimeout` is one deadline for the whole call: every try, the waits between retries and the read of the response. It was a timeout for each try. `DownloadFile` uses it as the most time to wait for the next bytes of the file, where it had none.

### Changed before the first release

These make the Go, Python and Node SDKs use the same names. There are no aliases for the old names.

- `Sandboxes.UpdateNetwork(ctx, id, rules)` is `Sandboxes.Update(ctx, id, meadow.SandboxUpdate{Network: rules})`, named after `updateSandbox`.
- `Keys.Current` is `Keys.GetCurrent`, named after `getCurrentKey`.
- `WithInsecureHTTP` is `WithAllowInsecureHTTP`.
- `ExecEvent.Type` is `ExecEvent.Event`, the name of the API's SSE field.
- `*meadow.Error` prints `404 sandbox_not_found: no such sandbox (request_id: req_123)`: the status, the error code, the message and the request id, with no `meadow:` prefix and no error type. An error body with no message prints `(no message)`.
- A nullable field of a response type is a plain pointer, or a nil slice or map, in place of `meadow.Nullable[T]`. Request types keep `Nullable[T]`. `internal/genpointers` does this after generation.
- The enum constants for a `null` enum member (such as `ExecFailureReasonLessThanNil`, with the value `"<nil>"`) are gone. A null field is a nil pointer.
- The README quickstart asks for the smallest sandbox: 1 CPU and 1024 MB.
