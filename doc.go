// Package meadow is the Go SDK for the Meadow API: machines, images,
// projects, keys, provider keys, usage, budgets, the audit log, and the
// people of an account.
//
// Model calls are not in this SDK. Meadow serves the OpenAI and Anthropic
// formats, so use the official OpenAI and Anthropic Go SDKs with Meadow's
// base URL for those.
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
// [Client.Machines] and [Client.Keys]. Every method takes a
// [context.Context] first, then its own arguments, then any number of
// [RequestOption] values for that call, such as [WithIdempotencyKey] and
// [WithRequestID]:
//
//	var requestID string
//	key, err := client.Keys.Create(ctx, meadow.KeyCreate{ProjectID: projectID},
//		meadow.WithRequestID(&requestID))
//
// The request and response types, such as [MachineCreate] and
// [MachineObject], are generated from the OpenAPI file in this module.
// Optional fields are pointers: [Ptr] makes one from a value. An optional
// request field that also takes null is a [Nullable], which an update sends
// only when you set it.
//
// # Machines
//
// [MachinesService.Create] returns a [Machine] handle. Its methods run
// commands and copy files, and its Close deletes it:
//
//	machine, err := client.Machines.Create(ctx, meadow.MachineCreate{
//		Image: meadow.Ptr("python:3.12-slim"),
//	}, &meadow.CreateMachineParams{Wait: meadow.Ptr(true)})
//	if err != nil {
//		return err
//	}
//	defer machine.Close()
//	result, err := machine.Exec(ctx, meadow.ExecRequest{Command: meadow.Shell("echo hello")})
//
// [Machine.ExecStream] returns a command's output as it is written, as an
// [ExecStream]. [Machine.Pause], [Machine.Resume] and [Machine.Snapshot]
// stop a machine, start it again and save it; [Client.Snapshots] and
// [Client.Volumes] hold what outlives a machine.
//
// # Lists
//
// A paged list returns its first [Page]. [Page.All] yields every item and
// fetches the next pages as it goes:
//
//	page, err := client.Machines.List(ctx, nil)
//	if err != nil {
//		return err
//	}
//	for machine, err := range page.All(ctx) {
//		if err != nil {
//			return err
//		}
//		fmt.Println(machine.ID)
//	}
//
// # Errors
//
// An error answer from the API is an [*Error]. Read its StatusCode and Code
// with [errors.As], or test the status with [IsNotFound], [IsConflict] and
// the other Is functions:
//
//	var apiErr *meadow.Error
//	if errors.As(err, &apiErr) && apiErr.Code == "machine_not_running" {
//		// the machine ended
//	}
//
// No answer at all is a [*ConnectionError]. A call that runs past its
// deadline is a [*TimeoutError]. A command stream that ends badly is a
// [*StreamError]. A machine that fails to start is a
// [*MachineFailedError], with the failure reason and the request id.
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
