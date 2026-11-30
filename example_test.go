package meadow_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/polymath-ai-labs/meadow-go"
)

// Options set the key, the address and the limits of a client. Without
// WithAPIKey and WithBaseURL, NewClient reads MEADOW_API_KEY and
// MEADOW_BASE_URL.
func ExampleNewClient() {
	client, err := meadow.NewClient(
		meadow.WithAPIKey("mdw_example"),
		meadow.WithBaseURL("https://api.usemeadow.ai"),
		meadow.WithTimeout(30*time.Second),
		meadow.WithMaxRetries(5),
	)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(client.BaseURL())
	// Output: https://api.usemeadow.ai
}

// The people operations act for a signed-in person, so the client sends the
// person's session token in place of an API key.
func ExampleWithSessionToken() {
	ctx := context.Background()
	sessionToken := "..." // from your sign-in flow
	client, err := meadow.NewClient(meadow.WithSessionToken(sessionToken))
	if err != nil {
		log.Fatal(err)
	}
	me, err := client.Me.Get(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(me.User.Email, len(me.Memberships))
}

// RequestOption values change one call. WithRequestID stores the id to quote
// to support, and WithIdempotencyKey lets you send a create again after an
// error without making a second key.
func ExampleWithIdempotencyKey() {
	ctx := context.Background()
	client, err := meadow.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	var requestID string
	key, err := client.Keys.Create(ctx, meadow.KeyCreate{ProjectID: "prj_example"},
		meadow.WithIdempotencyKey("create-ci-key-1"),
		meadow.WithRequestID(&requestID),
	)
	if err != nil {
		log.Fatalf("request %s: %v", requestID, err)
	}
	fmt.Println(key.ID)
}

// Page.All yields every item of a list and fetches the next pages as it goes.
func ExamplePage_All() {
	ctx := context.Background()
	client, err := meadow.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	page, err := client.Sandboxes.List(ctx, &meadow.ListSandboxesParams{
		Status: meadow.Ptr(meadow.SandboxStatusRunning),
	})
	if err != nil {
		log.Fatal(err)
	}
	for sandbox, err := range page.All(ctx) {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(sandbox.ID, sandbox.Status)
	}
}

// An error answer from the API is an *Error. errors.As reads its fields
// through any wrapping, and the Is functions test its status.
func ExampleError() {
	// err stands for an error that a method returned.
	err := fmt.Errorf("run tests: %w", &meadow.Error{
		StatusCode: 409,
		Code:       "sandbox_not_running",
		Message:    "sandbox is not running",
		RequestID:  "req_123",
	})

	var apiErr *meadow.Error
	if errors.As(err, &apiErr) && apiErr.Code == "sandbox_not_running" {
		fmt.Println("the sandbox ended; request", apiErr.RequestID)
	}
	fmt.Println(meadow.IsConflict(err))
	fmt.Println(err)
	// Output:
	// the sandbox ended; request req_123
	// true
	// run tests: 409 sandbox_not_running: sandbox is not running (request_id: req_123)
}

// A Nullable field is left out of the request until you set it, so an update
// changes only what you set. Null clears the field.
func ExampleNullable() {
	rename := meadow.KeyUpdate{Name: meadow.NullableValue("ci")}
	unlimited := meadow.KeyUpdate{MaxTokens: meadow.Null[int]()}
	for _, body := range []meadow.KeyUpdate{rename, unlimited, {}} {
		data, err := json.Marshal(body)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(string(data))
	}
	// Output:
	// {"name":"ci"}
	// {"max_tokens":null}
	// {}
}

// Shell runs a string through sh -c. Argv runs a list with no shell.
func ExampleShell() {
	for _, command := range []meadow.Command{
		meadow.Shell("echo $HOME"),
		meadow.Argv("python", "-c", "print(1)"),
	} {
		data, err := json.Marshal(command)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(string(data))
	}
	// Output:
	// "echo $HOME"
	// ["python","-c","print(1)"]
}
