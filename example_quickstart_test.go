package meadow_test

import (
	"context"
	"fmt"
	"io"
	"log"

	"github.com/polymath-ai-labs/meadow-go"
)

// This example creates a sandbox, runs a command in it, copies a file in and
// out, and deletes the sandbox when it returns. It needs MEADOW_API_KEY.
func Example() {
	if err := quickstart(context.Background()); err != nil {
		log.Fatal(err)
	}
}

// quickstart returns the first error, so the deferred Close always runs.
func quickstart(ctx context.Context) error {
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

	result, err := sandbox.Exec(ctx, meadow.ExecRequest{Command: meadow.Shell("echo hello")})
	if err != nil {
		return err
	}
	fmt.Print(result.Stdout)

	if err := sandbox.UploadFile(ctx, "/tmp/hello.txt", []byte("hi")); err != nil {
		return err
	}
	r, err := sandbox.DownloadFile(ctx, "/tmp/hello.txt")
	if err != nil {
		return err
	}
	defer r.Close()
	content, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	fmt.Println(string(content))
	return nil
}
