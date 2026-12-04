package meadow_test

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/polymath-ai-labs/meadow-go"
)

// Give these base URLs to the official OpenAI, Anthropic and Google SDKs,
// with a Meadow key as their API key.
func ExampleClient_OpenAIBaseURL() {
	client, err := meadow.NewClient(meadow.WithAPIKey("mdw_example"), meadow.WithBaseURL("https://api.usemeadow.ai"))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(client.OpenAIBaseURL())
	fmt.Println(client.AnthropicBaseURL())
	fmt.Println(client.GoogleBaseURL())
	// Output:
	// https://api.usemeadow.ai/v1
	// https://api.usemeadow.ai
	// https://api.usemeadow.ai
}

// WithCheck turns a nonzero exit into a *meadow.ExitError with the exit
// code, stdout and stderr.
func ExampleWithCheck() {
	client, err := meadow.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	sandbox, err := client.Sandboxes.Get(context.Background(), "sbx_example")
	if err != nil {
		log.Fatal(err)
	}
	_, err = sandbox.Exec(context.Background(), meadow.ExecRequest{Command: meadow.Shell("make test")}, meadow.WithCheck())
	var exitErr *meadow.ExitError
	if errors.As(err, &exitErr) {
		fmt.Println("exit code", exitErr.ExitCode)
		fmt.Print(exitErr.Stderr)
	}
}

// sandbox.Files holds the file operations of one sandbox.
func ExampleSandboxFiles_Read() {
	client, err := meadow.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	sandbox, err := client.Sandboxes.Get(ctx, "sbx_example")
	if err != nil {
		log.Fatal(err)
	}
	if err := sandbox.Files.Write(ctx, "/tmp/hello.txt", []byte("hello\n")); err != nil {
		log.Fatal(err)
	}
	data, err := sandbox.Files.Read(ctx, "/tmp/hello.txt")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s", data)
}
