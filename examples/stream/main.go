// Command stream prints the output of a command as the machine writes it.
package main

import (
	"context"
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
	machine, err := client.Machines.Create(ctx, meadow.MachineCreate{
		Image:          meadow.Ptr("python:3.12-slim"),
		TimeoutSeconds: meadow.Ptr(600),
	}, &meadow.CreateMachineParams{Wait: meadow.Ptr(true)})
	if err != nil {
		return err
	}
	defer machine.Close()

	stream, err := machine.ExecStream(ctx, meadow.ExecRequest{
		Command: meadow.Shell("for i in 1 2 3; do echo line $i; sleep 1; done; echo done >&2; exit 3"),
	})
	if err != nil {
		return err
	}
	defer stream.Close()
	for stream.Next() {
		event := stream.Event()
		switch event.Event {
		case "stdout":
			fmt.Print(event.Data)
		case "stderr":
			fmt.Fprint(os.Stderr, event.Data)
		case "exit":
			fmt.Println("exit code", event.ExitCode)
		}
	}
	return stream.Err()
}
