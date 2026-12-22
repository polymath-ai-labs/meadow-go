# Changelog

All notable changes to this module are listed here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the module follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html). Before 1.0.0 a minor version can break the API.

## [Unreleased]

## [0.5.6] - 2026-12-22

Generated from the Meadow API spec at commit `c3b23efa8256efbdd86995144e0160d041d6d4fb`.

### Added

- Delete project bus channels with `Client.Bus.DeleteChannel`.
- Manage personal agent harness profiles with `Client.AgentProfiles` (`List`, `Create`, `Get`, `Update`, `Delete`) and start machines with `MachineCreate.Profile`.
- Store and manage personal model provider API keys with `Client.UserAPIKeys` (`List`, `Put`, `Delete`) and `UserAPIKeyCredentials`.
- Start, poll, cancel, and complete user-level coding agent sign-ins with `Client.UserAgentLogins` (`Start`, `Get`, `Cancel`, `SubmitCode`), and rename stored sign-ins in place with `Client.AgentCredentials.Rename`.
- Filter active machines with `ListMachinesParams.ActiveOnly` and filter keys by project with `ListKeysParams.ProjectID`.

### Changed

- Synced the OpenAPI spec to GA `1.0.0` at commit `c3b23efa` and removed private beta wording from `README.md` and package docs.

## [0.5.5] - 2026-12-17

Generated from the Meadow API spec at commit `0b15cadd83706fa7c3180b0ec4ccd5837bc94761`.

### Added

- Send and acknowledge machine inbox messages. Use `Client.Bus` to create channels and exchange messages.
- Start and track project agent sign-ins. Copy or verify stored sign-ins. Rotate or detach a machine sign-in.
- Set an hourly price cap with `MachineRouting.MaxUSDPerHour`. Extend a machine lifetime with `MachineUpdate.ExtendBySeconds` or enable automatic extensions on create.
- Subscribe to `machine.expiring` events and set a per-machine webhook secret.

## [0.5.4] - 2026-12-16

Generated from the Meadow API spec at commit `42e9fa537f893b3d22dc3365920e616249f235a1`.

### Added

- `MachineObject.ResumedAt` (and `Machine.ResumedAt`) as `*time.Time` (`resumed_at`) for the UTC timestamp of the most recent resume from paused state.

### Changed

- Updated spec and generated documentation for explicit BYOC host placement (`provider.only: ["byoc"]` with `isolation: "host"`), `owned_first` cloud overflow, BYOC one-shot `command` support, interactive BYOC teardown, and active-member budget notification email validation.
- Updated `README.md` and `MachinesService` docs to remove stale Daytona-only desktop wording and document explicit BYOC host placement (`provider.only: ["byoc"]` with `isolation: "host"`).

## [0.5.3] - 2026-12-15

Generated from the Meadow API spec at commit `ec5e510f190d660ddbbfa12ed918f31eee8c3a29`.

### Added

- Project budget notification channel updates: `client.Budgets.UpdateProjectNotificationChannel(ctx, projectID, body)` calls `PATCH /v1/projects/{project_id}/budget/notification-channel` with `BudgetNotificationChannelPatch` and returns `*Budget`.
- `AlertEventPreference.UnavailableReason` alongside `AlertDeliveryStateAlertDeliveryStateUnavailable` to explain why an alert channel cannot deliver yet.
- Updated spec and generated documentation for `DesktopStream` multi-replica takeover and `view_only` behavior and `MachineRouting` explicit-only provider guidance.

## [0.5.2] - 2026-12-15

Generated from the Meadow API spec at commit `dff5ba81ad4c361a1d92233921e4acbc6779bed4`.

### Added

- Provider enums now list all 53 active providers (26 machine providers), adding `lambda`, `beam`, and `modalmodelapis` across machine routing, images, skipped providers, and key `allowed_machine_providers`.
- Project alert preferences: `client.Projects.GetAlertPreferences(ctx, projectID)` and `client.Projects.SetAlertPreferences(ctx, projectID, body)` call `GET` and `PUT /v1/projects/{project_id}/alert-preferences` and return `*ProjectAlertPreferences`.
- `GetMachineMetricsParams.CachedOnly` to read cached control-plane pressure and metrics state without calling the provider or running a guest script.
- Updated spec and generated types for `DesktopInputConflict` (`desktop_human_in_control` 409 responses) and updated desktop stream kinds (`meadow_proxy` and `novnc_page`).

### Fixed

- `scripts/prepare_spec.py` now parses OpenAPI 3.1 YAML with YAML 1.2 boolean rules so unquoted string enum values like `off` in `AlertDeliveryState` stay strings instead of becoming `false`.

## [0.5.1] - 2026-12-15

Generated from the Meadow API spec at commit `5259129209f735b716d460394ee4a9de1bb0e44a`.

### Added

- Provider enums now list all 50 active providers (24 machine providers), adding `aws`, `gcp`, and `runpod` across machine routing, images, skipped providers, and key `allowed_machine_providers`.
- Passive machine status: `client.Machines.Status(ctx, machineID)` and `machine.GetStatus(ctx)` call `GET /v1/machines/{machine_id}/status` and return `*MachineStatusSnapshot` without touching idle activity or calling the provider.
- `MachineMetrics.ResourcePressure` (`*MachineResourcePressure`) for advisory memory and disk pressure readings.
- `Me.SelfServeEligible` on `GET /v1/me`.

## [0.5.0] - 2026-12-15

Generated from the Meadow API spec at commit `414073c707520b24abf98fe0413afa35bf884f87`.

### Added

- Provider enums now list 47 providers, adding `boxd`, `byoc`, and `digitalocean`.
- `MachineCreate` now includes `ModelAccess` (`*MachineModelAccess`), `TTLSeconds`, `NoAutoStop`, `Environment`, `NoEnv`, `AutoExtendOnPrompt`, `QueueTimeoutSeconds`, `PrivateOwnerOnly`, and `AllowReservedLease`.
- `Resources` now includes `Size` for preset machine sizes, and `MachineRouting` includes `AllEnabled`. `MachineRouteCandidate` adds `Gpu` (`*MachineRouteGPU`) and `ReservedPeriodSeconds` for GPU and macOS routing.
- `MachineObject` (and `*Machine`) now includes `ModelAccessKeyID`, `EnvironmentID`, `NoEnv`, `AutoExtendOnPrompt`, `PrivateOwnerOnly`, `OwnerUserID`, `QueueExpiresAt`, `QueueReason`, and `PollAfterSeconds`.
- `MachineStatusQueued` (`"queued"`) and failure reasons `queue_timeout` and `queue_admission_refused` for the opt-in capacity queue. `WaitRunning` keeps polling while a machine is `queued`.

### Changed

- `openapi.yaml` continues to exclude newer operations this SDK does not yet wrap, listed in `scripts/prepare_spec.py`: machine connections, machine environments, agent conversations and steer/interrupt calls, private agent logins, CI installations/jobs/caches, BYOC routes, and dashboard-only machine routes.

## [0.4.0] - 2026-12-14

Generated from the Meadow API spec at commit `445ad5ad5510d81c4804839d185c441df3742f7f`.

### Breaking

- Sandboxes are machines. `client.Sandboxes` is `client.Machines` (`*MachinesService`), the `*Sandbox` handle is `*Machine`, and `*SandboxFailedError` is `*MachineFailedError` with `MachineID`. Every `Sandbox` type is now `Machine` (`MachineCreate`, `MachineObject`, `MachineStatus`, `MachineRoute` and the rest), and the routes are under `/v1/machines`. Machine ids start with `mch_`. There are no aliases for the old names.
- `MachineUpdate.Network` is a pointer, since an update can change env, labels, size or lifetime too.
- `RegistryAuth` is a named type on `MachineCreate` and `ImageCreate`.
- The key scope `sandboxes` is `machines`.

### Added

- `Machines.Fork`, `Recover`, `AttachAgentSignIn`, `Logs`, `Metrics`, `ReloadVolumes`, `PublishPort`, `UnpublishPort`, `RevokeSSHAccess`, `RunCode` and `DesktopActions`, also on a `Machine`.
- File calls: `Machines.ListFiles`, `StatFile`, `DeleteFile`, `MoveFile`, `CopyFile` and `MakeDirectory`, also on a `Machine`.
- `Agents` on `MachineCreate` starts a machine with up to three coding agents signed in, `antigravity` among them.
- `client.Networks` (`Create`, `List`, `Get`, `Delete`) for private networks, and `PrivateNetworkID` on `MachineCreate`.
- `client.EgressSecrets` (`List`, `Put`, `Delete`), and `EgressSecrets` on `MachineCreate`. `Value` on `EgressSecretPut` prints hidden.
- `client.MachineSecrets` (`List`, `Put`, `Delete`), `MachineSecrets` on `MachineCreate` and `MachineObject`, and `Machines.AttachMachineSecret` (also on `Machine`) to store and attach project machine secrets as environment variables or mode 0600 files under `$HOME`. `Value` on `MachineSecretPut` prints hidden.
- `MachineUpdate.IdleTimeoutSeconds` (`Nullable[int]`) on `Machines.Update` to change or clear (`meadow.Null[int]()`) a machine's idle timeout.
- `ModelLimit` and `MachineLimit` on `KeyCreate`, `KeyUpdate` and `Key`: spend caps for model calls and for machines on top of `Limit`. A key reads what is left of each.
- `KeyCreateScopesMachineSecrets` and `KeyScopesMachineSecrets` (`"machine_secrets"`) for API keys that use machine secrets.
- `Me.SetupNeeded` on `GET /v1/me`.
- The enums that name a provider list all 44: the model providers and the machine providers `munito`, `blacksmith`, `hyperbrowser`, `boxesdev`, `sail`, `openrelay`, `agent37`, `kernel`, `offstage` and `starsling`.
- Log lines and code interpreter output print as their length, and `MachineUpdate` prints the env values it sets hidden.

### Changed

- `openapi.yaml` leaves out the newer operations this SDK has no method for yet, listed in `scripts/prepare_spec.py`: sidecars, desktop recordings and accessibility, code contexts, the extra file calls, provider templates, the StarSling routes and a few more.

### Fixed

- `DesktopStream.Format`, `String`, and `GoString` now hide `Ticket` along with `URL` and `WebsocketURL`.
- `CodeRunResult.Format`, `String`, and `GoString` now hide `Error`. `CodeError` and `CodeResult` also format their sensitive fields hidden when printed directly.
- `MachineCreate` and `MachineRouting` formatting now hides Daytona `outbound_proxy_url` and inline E2B `mcp` credentials.
- Error sanitization now covers short secret values in `MachineSecretPut`, `EgressSecretPut`, registry cloud keys, proxy URLs, and inline MCP configs.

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
