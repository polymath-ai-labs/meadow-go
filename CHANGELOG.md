# Changelog

All notable changes to this module are listed here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the module follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html). Before 1.0.0 a minor version can break the API.

## [Unreleased]

Generated from the Meadow API spec at commit `6cee86475a80e74a99b2e51672732d5c9bd261ff`.

### Added

- `Files` on the client and on a `Sandbox` (`sandbox.Files`), with every file operation of the spec: `Read`, `Write`, `Upload`, `UploadTar`, `Download`, `DownloadTar`, `List`, `Stat`, `Mkdir`, `Move`, `Copy`, `Delete`, `Chmod`, `SetPermissions`, `Symlink`, `Search`, `SearchContents`, `Find`, `Replace`, `ReadMany`, `WriteMany`, `SignLink`, `RevokeLinks` and `Watch`. All but the first six and `RevokeLinks` are behind feature flags that may be off for the account.
- `Models.List`, `Get`, `ListGemini` and `GetGemini` read the models a key can reach. `Client.OpenAIBaseURL`, `AnthropicBaseURL` and `GoogleBaseURL` return the base URL to give each official SDK.
- `Ports` on a `Sandbox` (`Get`, `Publish`, `Unpublish`, `ListForExec`), and `Sandboxes.PublishPort`, `UnpublishPort` and `ListExecPorts`.
- `Sandboxes.GetDesktopScreenRegion` returns one region of the screen.
- `WithCheck` makes a nonzero exit of `Exec` or `ExecStream` a `*ExitError` with `ExitCode`, `Stdout` and `Stderr`. Its text holds the exit code and output sizes only.
- `WithStdout` and `WithStderr` call a function with each chunk of an `ExecStream`, and `ExecStream.Wait` reads the stream to its end and returns the exit event.
- `Error.Hint` and `Error.DocsURL` hold the API's `hint` and `docs_url` when it sends them, and the error text includes them. Both are empty when it sends neither.
- The new fields and types of the spec, such as `SandboxUpdate.TimeoutSeconds`, `Labels`, `Env` and `Resources`, and a named `RegistryAuth`.
- A method for every operation of the spec that a client calls. Many are behind feature flags that may be off for the account, and each method's doc names its flag.
  - On a `Sandbox` and on the client: `Sidecars` (`List`, `Get`, `Start`, `Terminate`, `Exec`, `ReadFile`, `WriteFile`), `Code` (`Run`, `RunStream`, `ListContexts`, `DeleteContext`, `RestartContext`), `Recordings` (`List`, `Start`, `Stop`, `Delete`, `Download`) and `Accessibility` (`GetTree`, `FindNodes`, `RunAction`).
  - On a `Sandbox`: `Mounts` (`Add`, `Remove`) and `SSH` (`Create`, `Revoke`), and the methods `Fork`, `Recover`, `ListLogs`, `GetMetrics`, `ReloadVolumes`, `AttachExec`, `CreateMCPToken`, `GetDesktopInfo` and `ListDesktopWindows`. Each is also on `Sandboxes` with the sandbox id first (`Mount`, `Unmount`, `RevokeSSHAccess` and so on).
  - `Fork` returns a `*Sandbox` for each copy, and a `*SandboxFailedError` with `StartedIDs` when a copy fails, as `CreateBatch` does. `Recover` returns a `*Sandbox` and updates the handle.
  - `CodeRunStream` reads a streamed code run: `Next`, `Event`, `Err`, `Close`, and `Wait`, which returns the whole `CodeRunResult`. An `error` event is what the code raised, not a failure of the stream.
  - On the client: `Networks` (`Create`, `List`, `Get`, `Delete`), `EgressSecrets` and `MCPSecrets` (`List`, `Put`, `Delete`), `ProviderTemplates` (`List`, `Cleanup`, `ListTags`, `AssignTags`, `DeleteTags`) and `ProviderWebhooks` (`ListE2B`, `CreateE2B`, `DeleteE2B`).
  - `Volumes.Fork`, `Images.GetBuildLogs`, `Providers.GetAccountFacts`, and `ProviderKeys.SetZDR` and `DeleteZDR`.
- The calls that run or make something are sent once (`Code.Run`, `Sidecars.Exec`, `Sidecars.Start`, `Recordings.Start`, `Accessibility.RunAction`, `Networks.Create`, `ProviderWebhooks.CreateE2B`, `Sandboxes.Mount`). `Sandboxes.Fork` and `Volumes.Fork` carry one Idempotency-Key across their retries.
- fmt prints hidden what grants access or may hold a secret: the terminal ticket and its WebSocket address (`ExecAttach`), the MCP gateway's token and URL, a webhook receiver's signing secret, the value of an `EgressSecretPut` or `MCPSecretPut`, and as its length the output of a code run or a sidecar command and each line of a sandbox log or a build log. An error never repeats a secret value the request sent.
- `TestEveryOperationHasAMethod` maps every operation of the spec to a method, except 7 that no client calls, each listed in `noMethod` with its reason: `getHealth`, `getReady`, `getOpenAPISpec`, `receiveE2BWebhook`, `startBoatOAuth`, `finishBoatOAuth` and `createPlaygroundKey`.
- Key spend and filtering fields from the spec: `ListKeysParams.Source`, `Key.Source`, `SpendHeaders`, `ToolHold`, `ToolHoldEffect`, `LimitReserved`, `LimitAvailable`, `ZdrStoredObjects`, and `pause_sandboxes` for `LimitAction` on `Key`, `KeyCreate` and `KeyUpdate`.
- Sandbox pause and spend-limit fields: `SandboxObject.PausedDeleteAt` and `SandboxStatusReasonSpendLimit`.
- Usage and generation outcome fields: `ListUsageRequestsParams.Outcome` (`CallOutcome`), `AttemptTrailEntry`, outcome and attempt trail fields on `UsageRequest` and `Generation`, cut and cancelled counts on `UsageTotals`, and try counts on `UsageModelStats`.
- `Error.ProviderStatus` and `Error.ProviderCode` hold the provider HTTP status and provider error code on sandbox routes that return them, and `Attempt` sanitization covers its new string fields.
- `examples/code` runs code in a sandbox's interpreter, and the README covers the new groups.

### Changed

- `Sandboxes.Pause` and `Resume`, also on a `Sandbox`, take an optional `*SandboxPauseRequest` and `*SandboxResumeRequest`, nil for none, for `Force` and for `Reboot`, `Resources` and `Reservation`. `Sandboxes.CreateSSHAccess` takes an optional `*SSHAccessRequest` for `TTLSeconds`. Pass nil to keep the old behaviour.
- The unused types `UnmountSandboxSnapshotParams`, `ListProviderTemplateTagsParams`, `DownloadSandboxSidecarFileParams` and `UploadSandboxSidecarFileParams` are gone: their methods take the path or template as an argument.
- `SandboxUpdate.Network` is a pointer: the update takes one of several fields now.
- `RegistryAuth` on `SandboxCreate` and `ImageCreate` is the named type `RegistryAuth`, with AWS and GCP fields.
- `UploadFile`, `DownloadFile` and `DownloadFileBytes` call `Files.Write`, `Files.Download` and `Files.Read`. They behave as before.
- An error hides the text of an uploaded file, and each of its lines, when the answer echoes it.
- `make check-generated`, which CI now runs, also fails on a generated file that is not committed.

## [0.3.0] - 2026-12-04

Generated from the Meadow API spec at commit `530b30529136a925a8bd489a0a44d28ffaf57547`.

### Added

- Pause and resume: `Sandboxes.Pause` and `Resume`, also on a `Sandbox`. A sandbox created with `Capabilities: &[]string{"pause"}` stops and keeps its files.
- Snapshots: `Sandboxes.Snapshot`, also on a `Sandbox`, saves a sandbox's files, or its memory too. `Snapshots.List`, `Get` and `Delete` read and delete them, and `Snapshots.WaitReady` waits until one is ready. `SnapshotID` on `SandboxCreate` starts a sandbox from one.
- Volumes: `Volumes.Create`, `List`, `Get` and `Delete`, and `Volumes` on `SandboxCreate` to mount them.
- `Sandboxes.CreateBatch` starts up to 20 copies of one sandbox from one request and returns them in order.
- The desktop: `Sandboxes.GetDesktopScreen` returns a PNG of the screen, `SendDesktopInput` sends one click, drag, scroll, text or key press, and `GetDesktopStream` returns a short-lived link to the live desktop (`Kind`, `URL`, `WebsocketURL`, `ViewOnly`, `ExpiresAt`), with `TTLSeconds` and `ViewOnly` in its params. All three are on a `Sandbox` too. The link is a bearer credential, and it prints hidden.
- `Providers.List` and `Get` list each sandbox provider's configurations, capabilities, access and egress price.
- `AgentCredentials.List`, `Put` and `Delete` store the Codex and Claude Code sign-ins a sandbox can start with. `Agent` and `AgentSignIn` on `SandboxCreate` use them.
- `Images.Register` records images you already have at a provider. `Images.Create` stays for a Dockerfile.
- `ProviderKeys.ListModalEnvironments` lists the environments a Modal token can see.
- `Invites.Resend` emails an open invite again. `Invite` has `EmailStatus`, `EmailSentAt` and `EmailError`.
- More create options on `SandboxCreate`: `Capabilities` (such as `"pause"` or `"always_on"`), `Isolation`, `Os`, a top-level `Gpu` (`meadow.GPU("H100")` or `meadow.GPUs(2, "H100", "A100")`), `Reservation` for a macOS sandbox, and `Ignore` on `SandboxRouting`. A create with no image starts each provider's default image.
- `Keys.GetCurrent` returns `Features`, the feature flags of the key's account and project, and `AccountID`. `Me.Get` returns `AccountID` too.
- Always-on sandboxes: `AlwaysOn`, `AlwaysOnWindow` and `StatusReason` on a sandbox, and `MaxAlwaysOnSandboxes` on a project.
- Network use: `NetworkUsage` (bytes sent and received, and the egress cap when it was reached) and `Cost.EgressCost` on a sandbox, network figures in the usage report, and `MaxEgressGb` on keys and projects.
- `DefaultOutputCap` on keys and projects.
- `TimeoutSeconds` and `IdleTimeoutSeconds` on a sandbox.
- `Error.Details` holds the details object of an API error, such as the providers a create left out with `no_eligible_provider`. The error text includes it.
- `SandboxFailedError` when a sandbox fails to start, with `SandboxID`, `Code` (the failure reason), `SpendCode`, `RequestID`, `Attempts`, and for a batch `Failed` and `StartedIDs`. It hides what the create sent.
- `FeatureDisabledError` for a 403 `feature_disabled`, with `Feature`, the flag that is off. It still matches `*meadow.Error` and `IsPermissionDenied`.
- `ProviderKey.ProjectID`, and `ProjectID` on `ProviderKeyWrite` and `NamedProviderKeyWrite`.
- `FormatConversion` in project routing.
- The sandbox providers `e2b`, `blaxel`, `vercel`, `instabox`, `primeintellect` and `boat` in the enums that name a provider.

### Changed

- `WaitRunning` keeps polling a sandbox status it does not know, until its timeout, and never reports success for one. It used to return an error at once. A `paused` sandbox ends the wait with an error.
- `Sandboxes.Exec` with no `TimeoutSeconds` waits 630 seconds, past Meadow's 600 second default. It waited 90.
- A provider key belongs to one project, and a project holds up to 10 keys of each provider. The provider key methods act on the project in context: the API key's own project, or for a session token the project in the `x-meadow-project` header.
- `ProviderKeys.Delete` and `DeleteKey` return 409 `provider_key_in_use` for a key that still has sandboxes on it.

### Breaking

- `Sandboxes.Create` returns a `*meadow.SandboxFailedError` when the sandbox failed. It used to return the failed sandbox and no error. `WaitRunning` returns one too when the sandbox fails.
- `ImageCreate.Dockerfile` is a `*string`, because an image create takes `Dockerfile` or `Builds`. Write `meadow.Ptr("FROM ...")`.
- `Sandboxes.Create` refuses `Count` above 1 before sending anything. Use `CreateBatch`.
- `Only` and `Order` on `SandboxRouting` are `[]meadow.SandboxProviderRef`, so they can name one key, such as `"daytona:ci"`. `SandboxRoutingOnly` and `SandboxRoutingOrder` are removed.

### Deprecated

- `ProjectIds` on `ProviderKeyWrite`, `NamedProviderKeyWrite` and `ProviderKey`. Use `ProjectID`.
- `ProjectIds` on `ProviderKeyUpdate`, with no replacement. A key cannot move between projects: store the credential in the other project with `SetKey`.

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
