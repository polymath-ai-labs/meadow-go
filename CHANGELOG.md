# Changelog

All notable changes to this module are listed here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the module follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html). Before 1.0.0 a minor version can break the API.

## [Unreleased]

## [0.1.0] - 2026-11-29

The first release. It is generated from the Meadow API spec at commit `37a4e22ec4a205ecbcf9cb8c561349a63d669217`.

### Added

- A method for every operation of the Meadow API outside the model routes: sandboxes (with the route preview `Sandboxes.PreviewRoute`), commands, files, ports, SSH, images, build contexts, projects and their members, keys (with rotation), provider keys (with `Verify`), usage, pricing, retention, budgets, the audit log, members, invites, the signed-in person (`Me`) and access requests. A test fails when an operation of `openapi.yaml` has no method.
- `WithSessionToken` for the people operations, which need a signed-in person's session token. A client has one credential: an API key or a session token. `NewClient` trims spaces, tabs and line breaks from both ends of it, and refuses one with a line break or a NUL character inside. `Usage.GetPricing`, `Invites.GetLink` and `AccessRequests.Create` send no credential.
- The same method names as the Python and Node SDKs, in Go's casing.
- Types generated from the Meadow OpenAPI file with oapi-codegen. Optional fields are pointers. Optional fields of request types that also take null are `meadow.Nullable[T]` (`meadow.Null[T]()`, `meadow.NullableValue(v)`), so an update sends only what you set. Response types use plain pointers.
- Retries with backoff that follow `retry-after` and `x-should-retry`, an `Idempotency-Key` reused across the retries of a sandbox, image, key or project create and a background command (none is sent automatically on a session token, which the server refuses it on), and one deadline per call that covers every try and the read of the response.
- Options for one call on every method: `WithIdempotencyKey`, `WithHeader`, `WithRequestTimeout`, `WithRequestMaxRetries` and `WithRequestID`. Client options: `WithAPIKey`, `WithSessionToken`, `WithBaseURL`, `WithAllowInsecureHTTP`, `WithHTTPClient`, `WithMaxRetries`, `WithTimeout`, `WithDefaultHeader`, `WithMaxResponseBytes` and `WithMaxDownloadBytes`.
- `*meadow.Error` with the fields of Meadow's error envelope. `Message` is the server's message; `Error()` prints `404 sandbox_not_found: no such sandbox (request_id: req_123)`, the same text as the Python and Node SDKs.
- Cursor pages with `Page.All` and `Page.NextPage`. `Sandboxes.List` yields `*meadow.Sandbox` handles, as `Get` returns.
- A `Sandbox` handle that `Close` deletes, `WaitRunning` with a 5 minute wait and a 1 second poll by default (`WaitRunningParams`), and `ExecStream` for output as it is written.
- Safety: redirects are refused; the base URL must be https (or a loopback http host) and keeps its path; ids are checked before a request; JSON responses are read up to 32 MiB and downloads up to 2 GiB; exec streams are bounded; every value a public function returns prints no key or session token, and the fields that hold a secret print as `[redacted]`; error fields are sanitized of what the request sent and of credential shapes.
- `scripts/update-spec` (`make update-spec`) takes a new API spec and regenerates. `openapi.yaml` names the API commit it came from. A test checks that every example in it is synthetic.
- `README.md`, `CONTRIBUTING.md`, `SECURITY.md` and `THIRD_PARTY_NOTICES.md`.
