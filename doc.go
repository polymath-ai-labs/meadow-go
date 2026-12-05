// Package meadow is the Go SDK for the Meadow API: sandboxes, images,
// projects, keys, provider keys, usage, budgets, the audit log, and the
// people of an account.
//
// Model calls are not in this SDK. Meadow serves the OpenAI, Anthropic and
// Gemini formats, so use the official OpenAI, Anthropic and Google Go SDKs
// with the base URL that [Client.OpenAIBaseURL], [Client.AnthropicBaseURL]
// or [Client.GoogleBaseURL] returns. [ModelsService] lists the models a key
// can reach.
//
// # Client
//
// [NewClient] reads MEADOW_API_KEY, and MEADOW_BASE_URL when it is set:
//
//	client, err := meadow.NewClient()
//	if err != nil {
//		return err
//	}
//
// [Option] values such as [WithAPIKey], [WithBaseURL] and [WithTimeout]
// change that. The people operations act for a signed-in person and need
// [WithSessionToken] in place of an API key. A [Client] is safe for
// concurrent use and needs no Close.
//
// # Calls
//
// The client has one field per group of operations, such as
// [Client.Sandboxes] and [Client.Keys]. Every method takes a
// [context.Context] first, then its own arguments, then any number of
// [RequestOption] values for that call, such as [WithIdempotencyKey] and
// [WithRequestID]:
//
//	var requestID string
//	key, err := client.Keys.Create(ctx, meadow.KeyCreate{ProjectID: projectID},
//		meadow.WithRequestID(&requestID))
//
// The request and response types, such as [SandboxCreate] and
// [SandboxObject], are generated from the OpenAPI file in this module.
// Optional fields are pointers: [Ptr] makes one from a value. An optional
// request field that also takes null is a [Nullable], which an update sends
// only when you set it.
//
// # Sandboxes
//
// [SandboxesService.Create] returns a [Sandbox] handle. Its methods run
// commands and copy files, and its Close deletes it:
//
//	sandbox, err := client.Sandboxes.Create(ctx, meadow.SandboxCreate{
//		Image: meadow.Ptr("python:3.12-slim"),
//	}, &meadow.CreateSandboxParams{Wait: meadow.Ptr(true)})
//	if err != nil {
//		return err
//	}
//	defer sandbox.Close()
//	result, err := sandbox.Exec(ctx, meadow.ExecRequest{Command: meadow.Shell("echo hello")})
//
// [Sandbox.ExecStream] returns a command's output as it is written, as an
// [ExecStream]. [Sandbox.Pause], [Sandbox.Resume] and [Sandbox.Snapshot]
// stop a sandbox, start it again and save it; [Client.Snapshots] and
// [Client.Volumes] hold what outlives a sandbox.
//
// A [Sandbox] holds one field per group of operations on it: Files, Ports,
// Sidecars, Code, Recordings, Accessibility, Mounts and SSH. The client
// holds the same groups with the sandbox id first, such as [Client.Code],
// and the groups that belong to the project, such as [Client.Networks] and
// [Client.EgressSecrets]. An operation that is a single call, such as
// [Sandbox.Fork] or [Sandbox.ListLogs], is a method of the sandbox. Many of
// them are behind feature flags that may be off for the account: each
// method's doc names its flag.
//
// # Lists
//
// A paged list returns its first [Page]. [Page.All] yields every item and
// fetches the next pages as it goes:
//
//	page, err := client.Sandboxes.List(ctx, nil)
//	if err != nil {
//		return err
//	}
//	for sandbox, err := range page.All(ctx) {
//		if err != nil {
//			return err
//		}
//		fmt.Println(sandbox.ID)
//	}
//
// # Errors
//
// An error answer from the API is an [*Error]. Read its StatusCode and Code
// with [errors.As], or test the status with [IsNotFound], [IsConflict] and
// the other Is functions:
//
//	var apiErr *meadow.Error
//	if errors.As(err, &apiErr) && apiErr.Code == "sandbox_not_running" {
//		// the sandbox ended
//	}
//
// No answer at all is a [*ConnectionError]. A call that runs past its
// deadline is a [*TimeoutError]. A command stream that ends badly is a
// [*StreamError]. A sandbox that fails to start is a
// [*SandboxFailedError], with the failure reason and the request id.
// When the context ends a call, the error is the context's
// error. [ErrNoAPIKey], [ErrInvalidParam] and [ErrResponseTooLarge] are
// values to test with [errors.Is]. No error prints the API key.
//
// # Retries and deadlines
//
// By default a call is sent at most 3 times. A 429 is retried for every
// call, and a 5xx or a lost connection for calls that are safe to repeat;
// each method says when it is sent once. One deadline, 60 seconds by
// default, covers a whole call: every try, the waits between them and the
// read of the answer. See [WithTimeout] and [WithMaxRetries].
package meadow
