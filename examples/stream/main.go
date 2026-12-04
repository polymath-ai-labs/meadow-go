// Command stream prints the output of a command as the sandbox writes it.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"

	"github.com/polymath-ai-labs/meadow-go"
)

func main() {
	if err := run(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	client, err := meadow.NewClient()
	if err != nil {
		return err
	}
	sandbox, err := client.Sandboxes.Create(ctx, meadow.SandboxCreate{
		Image:          meadow.Ptr("python:3.12-slim"),
		TimeoutSeconds: meadow.Ptr(600),
	}, &meadow.CreateSandboxParams{Wait: meadow.Ptr(true)})
	if err != nil {
		return err
	}
	defer sandbox.Close()

	// WithStdout and WithStderr get each chunk as the sandbox writes it.
	// Wait reads the stream to its end and returns the exit event.
	stream, err := sandbox.ExecStream(ctx, meadow.ExecRequest{
		Command: meadow.Shell("for i in 1 2 3; do echo line $i; sleep 1; done; echo done >&2; exit 3"),
	},
		meadow.WithStdout(func(chunk string) { fmt.Print(chunk) }),
		meadow.WithStderr(func(chunk string) { fmt.Fprint(os.Stderr, chunk) }),
	)
	if err != nil {
		return err
	}
	exit, err := stream.Wait()
	if err != nil {
		return err
	}
	fmt.Println("exit code", exit.ExitCode)

	// With WithCheck, a nonzero exit is a *meadow.ExitError.
	_, err = sandbox.Exec(ctx, meadow.ExecRequest{Command: meadow.Shell("echo oops >&2; exit 2")}, meadow.WithCheck())
	var exitErr *meadow.ExitError
	if errors.As(err, &exitErr) {
		fmt.Printf("exit code %d, stderr %q\n", exitErr.ExitCode, exitErr.Stderr)
		return nil
	}
	return err
}
