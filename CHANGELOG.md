# Changelog

All notable changes to this module are listed here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the module follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html). Before 1.0.0 a minor version can break the API.

## [Unreleased]

Generated from the Meadow API spec at commit `95e1227f142bcfcdc3dfdf7bcd378087df968c3e`.

### Added

- `Sandboxes.Pause` and `Resume`, and `Pause` and `Resume` on a `Sandbox`. A sandbox created with `Capabilities: ["pause"]` stops and keeps its files.
- Snapshots: `Sandboxes.Snapshot` (and `Snapshot` on a `Sandbox`) saves a sandbox's files, or its memory too. `Snapshots.List`, `Get` and `Delete` read and delete them, and `Snapshots.WaitReady` polls until one is ready. `SnapshotID` on `SandboxCreate` starts a sandbox from one.
- Volumes: `Volumes.Create`, `List`, `Get` and `Delete`, and `Volumes` on `SandboxCreate` to mount them (`[]meadow.VolumeMount`).
- `Sandboxes.CreateBatch` starts up to 20 copies of one sandbox from one request (`count`) and returns them in order.
- `Sandboxes.GetDesktopScreen` returns a PNG of a sandbox's screen, and `SendDesktopInput` sends one click, drag, scroll, text or key press. Both are on a `Sandbox` too.
- `Providers.List` and `Providers.Get` list each sandbox provider's configurations, capabilities and access.
- `AgentCredentials.List`, `Put` and `Delete` store the coding agent sign-ins (Codex, Claude Code) a sandbox can start with. `Put` and `Delete` act on a named sign-in, or on `default` when the name is empty. `Agent` and `AgentSignIn` on `SandboxCreate` use them.
- `Images.Register` records images you already have at a provider (`builds`). `Images.Create` stays for a Dockerfile.
- `ProviderKeys.ListModalEnvironments` lists the environments a Modal token can see.
- On `SandboxCreate`: `Capabilities`, `Isolation`, `Os`, a top-level `Gpu` (`meadow.GPU("H100")` or `meadow.GPUs(2, "H100", "A100")`), and `Ignore` on `SandboxRouting`. A create with no `Image`, `ImageID` or `SnapshotID` starts each provider's default image.
- `DefaultOutputCap` on `KeyCreate`, `KeyUpdate`, `ProjectCreate` and `ProjectUpdate`. On an update, `meadow.Null[int]()` clears it.
- `e2b`, `blaxel` and `vercel` as sandbox providers in the enums that name one. Meadow stores keys for `blaxel` and `vercel` but cannot run sandboxes on them yet.
- `SandboxStatusPaused`, and the `sandbox.paused` and `sandbox.resumed` webhook event types.
- `Error.Details` holds the details object of an API error, such as the providers a create left out with `no_eligible_provider` (`details.excluded`). `Error()` adds it before the request id.
- `SandboxFailedError`, returned when a sandbox fails to start. It has `SandboxID`, `Code` (the `failure_reason`), `RequestID`, `Attempts`, and for a batch `Failed` and `StartedIDs`. It hides the strings the create sent.
- `Invites.Resend` emails an open invite again and returns it with the new email status.
- `Invite` has `EmailStatus` (`sent`, `pending`, `failed` or `not_sent`), `EmailSentAt` and `EmailError`: Meadow now emails an invite when it is made.
- `ProviderKey.ProjectID`, and `ProjectID` on `ProviderKeyWrite` and `NamedProviderKeyWrite`. A provider key belongs to one project.
- `FormatConversion` in project routing (`on` or `off`).

### Changed

- `Sandboxes.Create` returns a `*meadow.SandboxFailedError` when the answer holds a sandbox that failed. It returned the failed sandbox with no error. `WaitRunning` returns a `*meadow.SandboxFailedError` in place of its plain error when the sandbox fails. This breaks code that read `Status` for `failed` after a create with `Wait`.
- `WaitRunning` reads a sandbox status it does not know as not running yet and keeps polling until its timeout. It returned an error at once. A `paused` sandbox ends the wait with an error.
- `ImageCreate.Dockerfile` is a `*string`, because an image create takes `Dockerfile` or `Builds`. This breaks code that sets it to a string: use `meadow.Ptr("FROM ...")`.
- `Sandboxes.Create` refuses `Count` above 1 before any request. Use `CreateBatch`.
- `Sandboxes.Exec` with no `TimeoutSeconds` now waits 630 seconds. It waited 90. Since 2026-12-02 Meadow kills such a command after 600 seconds; it was 60.
- A provider key belongs to one project, and a project holds up to 10 keys of each provider, `daytona` and `modal` included. The named-key methods and the provider-level methods act on the keys of the project in context: the API key's own project, or for a session token the project in the `x-meadow-project` header, which a session token must send with `WithHeader` or `WithDefaultHeader`. The doc comments and the README say so.
- `ProviderKeys.Delete` and `DeleteKey` return 409 `provider_key_in_use` for a `daytona` or `modal` key that still has sandboxes on it. Disable the key with `UpdateKey` instead.
- The `Only` and `Order` fields of `SandboxRouting` are `[]meadow.SandboxProviderRef` (a string) instead of `[]meadow.SandboxRoutingOnly` and `[]meadow.SandboxRoutingOrder`, so they can name one key, such as `"daytona:ci"`. Those two types and their constants are removed. This breaks code that names them.

### Deprecated

- `ProjectIds` on `ProviderKeyWrite`, `NamedProviderKeyWrite` and `ProviderKey`. Use `ProjectID`.
- `ProjectIds` on `ProviderKeyUpdate`, with no replacement: leave it out. A key cannot move between projects: to use the same credential in another project, store it there with `SetKey`.

## [0.2.0] - 2026-11-30

Generated from the Meadow API spec at commit `f136951d787c7032b918db0ca98716c9fdd64c11`.

### Added

- `meadow.WithArchive("tar")` for `UploadFile`, `DownloadFile` and `DownloadFileBytes`: upload a directory as a tar, which the sandbox unpacks, or download one as a tar, as `archive="tar"` does in the Python and Node SDKs. Any other method returns an error when it is set.
- `DownloadFileBytes` on `Sandboxes` and on a `Sandbox` reads a file into memory, up to the client's download limit, as `download_file` and `downloadFile` do in Python and Node. `DownloadFile` still streams.
- Named provider keys: `ProviderKeys.SetKey`, `UpdateKey`, `DeleteKey`, `VerifyKey` and `Reorder`, with the same names in the Python and Node SDKs. A model provider holds up to 10 keys, tried in order. `ProviderKey` has `ID`, `Name`, `Position`, `Disabled` and `AllowedModels`.
- `Page.HasNextPage()` and `Page.Pages(ctx)`, an iterator over this page and each one after it, as `has_next_page` and `iter_pages` do in the Python SDK.

### Changed

- `Keys.Rotate` returns `*meadow.RotatedKey`, a new type with the same fields as `CreatedKey` (`Key` and `Secret`), so the three SDKs name the result alike. This breaks code that names `*meadow.CreatedKey` for a rotation's result; code that reads the fields is unchanged.
- `ProviderKeys.List` returns one entry per stored key, so a provider with several keys appears several times. `Set`, `Delete` and `Verify` act on the provider's first key.
- The `Only`, `Order` and `Ignore` fields of `ModelRouting` and `ProjectModelRouting` are `[]meadow.ProviderRef` (a string) instead of `[]meadow.ProviderSlug`, so they can name one key, such as `"anthropic:batch"`.

## [0.1.0] - 2026-11-30

The first release. It is generated from the Meadow API spec at commit `37a4e22ec4a205ecbcf9cb8c561349a63d669217`.

### Added

- A method for every operation of the Meadow API outside the model routes. A test fails when an operation of `openapi.yaml` has no method. The method names are the same in the Go, Python and Node SDKs, in each language's casing:

  | Field | Methods |
  | --- | --- |
  | `Sandboxes` | `Create`, `Get`, `List`, `PreviewRoute`, `Update`, `Delete`, `Exec`, `ExecStream`, `ExecBackground`, `GetExec`, `KillExec`, `WriteStdin`, `GetPortAccess`, `CreateSSHAccess`, `UploadFile`, `DownloadFile`, `WaitRunning` |
  | `Images` | `Create`, `Get`, `List`, `Delete`, `CreateBuildContext` |
  | `Projects` | `Create`, `Get`, `List`, `Update`, `Delete`, `ListMembers`, `AddMember`, `RemoveMember` |
  | `Keys` | `Create`, `Get`, `GetCurrent`, `List`, `Update`, `Rotate`, `Revoke` |
  | `ProviderKeys` | `List`, `Set`, `Delete`, `Verify` |
  | `Usage` | `Get`, `ListRequests`, `GetGeneration`, `GetPricing`, `GetRetention` |
  | `Budgets` | `Get`, `Set`, `Delete`, `GetProject`, `SetProject`, `DeleteProject` |
  | `AuditLogs` | `List` |
  | `Members` | `List`, `Update`, `Remove` |
  | `Invites` | `List`, `Create`, `Revoke`, `Accept`, `GetLink` |
  | `Me` | `Get`, `GetPreferences`, `SetPreferences` |
  | `AccessRequests` | `Create` |

- `Usage.GetGeneration` reads one model call by Meadow's request id or the provider's answer id, in OpenRouter's generation shape.
- `WithSessionToken` for the people operations, which need a signed-in person's session token. A client has one credential: an API key or a session token. `NewClient` trims spaces, tabs and line breaks from both ends of it, and refuses one with a line break or a NUL character inside. `Usage.GetPricing`, `Invites.GetLink` and `AccessRequests.Create` send no credential.
- Types generated from the Meadow OpenAPI file with oapi-codegen:
  - Optional fields are pointers. Optional fields of request types that also take null are `meadow.Nullable[T]` (`meadow.Null[T]()`, `meadow.NullableValue(v)`), so an update sends only what you set. Response types use plain pointers.
  - Every enum value starts with its type's name, such as `meadow.ImageStatusActive` and `meadow.ErrorRetrySafe`.
  - Numbers, such as costs and usage figures, are `float64`. A date is a `meadow.Date`, which embeds `time.Time`. An email is a `string`.
  - A `oneOf` has accessors named after its forms: `Command` has `FromShellCommand` and `FromArgvCommand` (`meadow.Shell` and `meadow.Argv` build one), and `ModelRoutingSort` has `FromModelRoutingSortBy` and `FromModelRoutingSortOptions`.
  - A project's routing is `meadow.ProjectRouting`, with `ProjectModelRouting` for model calls (including `Sort` and `MaxPrice`, whose caps are `json.Number`) and `SandboxRouting` for sandboxes.
- Retries with backoff that follow `retry-after` and `x-should-retry`, an `Idempotency-Key` reused across the retries of a sandbox, image, key or project create and a background command (none is sent automatically on a session token, which the server refuses it on), and one deadline per call that covers every try and the read of the response.
- Options for one call on every method: `WithIdempotencyKey`, `WithHeader`, `WithRequestTimeout`, `WithRequestMaxRetries` and `WithRequestID`. Client options: `WithAPIKey`, `WithSessionToken`, `WithBaseURL`, `WithAllowInsecureHTTP`, `WithHTTPClient`, `WithMaxRetries`, `WithTimeout`, `WithDefaultHeader`, `WithMaxResponseBytes` and `WithMaxDownloadBytes`.
- `*meadow.Error` with the fields of Meadow's error envelope. `Message` is the server's message; `Error()` prints `404 sandbox_not_found: no such sandbox (request_id: req_123)`, the same text as the Python and Node SDKs. `IsNotFound`, `IsRateLimited` and the other `Is...` helpers test the status.
- Cursor pages with `Page.All` and `Page.NextPage`. `Sandboxes.List` yields `*meadow.Sandbox` handles, as `Get` returns.
- A `Sandbox` handle that `Close` deletes, `WaitRunning` with a 5 minute wait and a 1 second poll by default (`WaitRunningParams`), and `ExecStream` for output as it is written.
- Safety: redirects are refused; the base URL must be https (or a loopback http host) and keeps its path; ids are checked before a request; JSON responses are read up to 32 MiB and downloads up to 2 GiB; exec streams are bounded; every value a public function returns prints no key or session token, and the fields that hold a secret print as `[redacted]`; error fields are sanitized of what the request sent and of credential shapes.
- `scripts/update-spec` (`make update-spec`) takes a new API spec and regenerates. `openapi.yaml` names the API commit it came from. A test checks that every example in it is synthetic.
- `README.md`, `CONTRIBUTING.md`, `SECURITY.md` and `THIRD_PARTY_NOTICES.md`.
