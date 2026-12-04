package meadow_test

import (
	"context"
	"fmt"
	"log"

	"github.com/polymath-ai-labs/meadow-go"
)

// Wait reads a streamed code run to its end and returns the whole result.
// What the code raised is in Error, not in the returned error.
func ExampleCodeRunStream() {
	client, err := meadow.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	stream, err := client.Code.RunStream(context.Background(), "sbx_example", meadow.CodeRunRequest{
		Language: meadow.CodeRunRequestLanguagePython,
		Code:     "print(6 * 7)",
	})
	if err != nil {
		log.Fatal(err)
	}
	result, err := stream.Wait()
	if err != nil {
		log.Fatal(err)
	}
	if result.Error != nil {
		log.Fatalf("%s: %s", result.Error.Name, result.Error.Value)
	}
	fmt.Print(result.Stdout)
}

// Fork returns a handle for each copy, so each can be closed on its own.
func ExampleSandbox_Fork() {
	client, err := meadow.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	sandbox, err := client.Sandboxes.Get(ctx, "sbx_example")
	if err != nil {
		log.Fatal(err)
	}
	forks, err := sandbox.Fork(ctx, meadow.SandboxForkCreate{Count: meadow.Ptr(2)}, &meadow.ForkSandboxParams{Wait: meadow.Ptr(true)})
	if err != nil {
		log.Fatal(err)
	}
	for _, fork := range forks {
		defer fork.Close()
		fmt.Println(fork.ID, fork.Status)
	}
}
