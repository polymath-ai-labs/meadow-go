package meadow_test

import (
	"context"
	"fmt"
	"io"
	"log"

	"github.com/polymath-ai-labs/meadow-go"
)

// This example creates a machine, runs a command in it, copies a file in and
// out, and deletes the machine when it returns. It needs MEADOW_API_KEY.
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
	machine, err := client.Machines.Create(ctx, meadow.MachineCreate{
		Image:          meadow.Ptr("python:3.12-slim"),
		TimeoutSeconds: meadow.Ptr(600),
	}, &meadow.CreateMachineParams{Wait: meadow.Ptr(true)})
	if err != nil {
		return err
	}
	defer machine.Close()

	result, err := machine.Exec(ctx, meadow.ExecRequest{Command: meadow.Shell("echo hello")})
	if err != nil {
		return err
	}
	fmt.Print(result.Stdout)

	if err := machine.UploadFile(ctx, "/tmp/hello.txt", []byte("hi")); err != nil {
		return err
	}
	r, err := machine.DownloadFile(ctx, "/tmp/hello.txt")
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
