// Command quickstart creates a machine, runs a command in it, copies a file
// in and out, then deletes the machine.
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

	machine, err := client.Machines.Create(ctx, meadow.MachineCreate{
		Name:  meadow.Ptr("my-first-machine"),
		Image: meadow.Ptr("python:3.12-slim"),
		// The smallest size: 1 CPU and 1024 MB. The default is 2 CPU and 4096 MB.
		Resources:      &meadow.Resources{CPU: meadow.Ptr(1.0), MemoryMb: meadow.Ptr(1024)},
		TimeoutSeconds: meadow.Ptr(600),
	}, &meadow.CreateMachineParams{Wait: meadow.Ptr(true)})
	if err != nil {
		return err
	}
	defer machine.Close() // deletes the machine
	if machine.Status != meadow.MachineStatusRunning {
		return fmt.Errorf("machine %s is %s", machine.ID, machine.Status)
	}
	fmt.Println("machine", machine.ID, "is running")

	result, err := machine.Exec(ctx, meadow.ExecRequest{
		Command: meadow.Shell("python --version && echo hello from the machine"),
	})
	if err != nil {
		return err
	}
	fmt.Print("exit code ", result.ExitCode, "\n", result.Stdout)

	if err := machine.UploadFile(ctx, "/tmp/greeting.txt", []byte("hello from my machine\n")); err != nil {
		return err
	}
	file, err := machine.DownloadFile(ctx, "/tmp/greeting.txt")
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
