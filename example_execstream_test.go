package meadow_test

import (
	"context"
	"fmt"
	"log"

	"github.com/polymath-ai-labs/meadow-go"
)

// Call Next until it returns false, then check Err. Close ends the request:
// defer it, so an early return closes the stream too.
func ExampleExecStream() {
	client, err := meadow.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	if err := runTests(context.Background(), client, "mch_example"); err != nil {
		log.Fatal(err)
	}
}

// runTests runs make test in a machine and prints its output as it is
// written.
func runTests(ctx context.Context, client *meadow.Client, machineID string) error {
	stream, err := client.Machines.ExecStream(ctx, machineID, meadow.ExecRequest{
		Command: meadow.Shell("make test"),
	})
	if err != nil {
		return err
	}
	defer stream.Close()
	for stream.Next() {
		event := stream.Event()
		switch event.Event {
		case "stdout", "stderr":
			fmt.Print(event.Data)
		case "exit":
			fmt.Println("exit code", event.ExitCode)
		}
	}
	return stream.Err()
}
