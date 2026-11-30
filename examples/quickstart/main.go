// Command quickstart creates a sandbox, runs a command in it, copies a file
// in and out, then deletes the sandbox.
package main

import (
	"context"
	"fmt"
	"io"
	"log"

	"github.com/polymath-ai-labs/meadow-go"
)

func main() {
	if err := run(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	// Reads MEADOW_API_KEY, and MEADOW_BASE_URL when it is set.
	client, err := meadow.NewClient()
	if err != nil {
		return err
	}

	sandbox, err := client.Sandboxes.Create(ctx, meadow.SandboxCreate{
		Name:  meadow.Ptr("my-first-sandbox"),
		Image: meadow.Ptr("python:3.12-slim"),
		// The smallest size: 1 CPU and 1024 MB. The default is 2 CPU and 4096 MB.
		Resources:      &meadow.Resources{CPU: meadow.Ptr(float32(1)), MemoryMb: meadow.Ptr(1024)},
		TimeoutSeconds: meadow.Ptr(600),
	}, &meadow.CreateSandboxParams{Wait: meadow.Ptr(true)})
	if err != nil {
		return err
	}
	defer sandbox.Close() // deletes the sandbox
	if sandbox.Status != meadow.SandboxStatusRunning {
		return fmt.Errorf("sandbox %s is %s", sandbox.ID, sandbox.Status)
	}
	fmt.Println("sandbox", sandbox.ID, "is running")

	result, err := sandbox.Exec(ctx, meadow.ExecRequest{
		Command: meadow.Shell("python --version && echo hello from the sandbox"),
	})
	if err != nil {
		return err
	}
	fmt.Print("exit code ", result.ExitCode, "\n", result.Stdout)

	if err := sandbox.UploadFile(ctx, "/tmp/greeting.txt", []byte("hello from my machine\n")); err != nil {
		return err
	}
	file, err := sandbox.DownloadFile(ctx, "/tmp/greeting.txt")
	if err != nil {
		return err
	}
	defer file.Close()
	content, err := io.ReadAll(file)
	if err != nil {
		return err
	}
	fmt.Print("downloaded: ", string(content))
	return nil
}
