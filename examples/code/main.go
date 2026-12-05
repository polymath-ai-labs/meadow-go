// Command code runs Python in a sandbox's code interpreter, keeps a
// variable between two runs, and streams the output of a third.
//
// It needs a key whose account has the sandbox-code-interpreter flag on, and
// the sandbox-code-extras flag for the streamed run. A flag that is off ends
// the program with the flag's name.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/polymath-ai-labs/meadow-go"
)

func main() {
	if err := run(context.Background()); err != nil {
		var off *meadow.FeatureDisabledError
		if errors.As(err, &off) {
			log.Fatalf("the %s feature is off for this account", off.Feature)
		}
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	client, err := meadow.NewClient()
	if err != nil {
		return err
	}
	sandbox, err := client.Sandboxes.Create(ctx, meadow.SandboxCreate{
		Capabilities:   &[]string{"code_interpreter"},
		TimeoutSeconds: meadow.Ptr(600),
	}, &meadow.CreateSandboxParams{Wait: meadow.Ptr(true)})
	if err != nil {
		return err
	}
	defer sandbox.Close() // deletes the sandbox

	// A new context keeps its variables for the next run that names it.
	first, err := sandbox.Code.Run(ctx, meadow.CodeRunRequest{
		Language:   meadow.CodeRunRequestLanguagePython,
		Code:       "x = 41",
		NewContext: meadow.Ptr(true),
	})
	if err != nil {
		return err
	}
	if first.ContextID == nil {
		return errors.New("the run returned no context id")
	}
	second, err := sandbox.Code.Run(ctx, meadow.CodeRunRequest{
		Language:  meadow.CodeRunRequestLanguagePython,
		Code:      "x + 1",
		ContextID: first.ContextID,
	})
	if err != nil {
		return err
	}
	if second.Error != nil {
		return fmt.Errorf("the code raised %s: %s", second.Error.Name, second.Error.Value)
	}
	for _, result := range second.Results {
		if result.Main && result.Text != nil {
			fmt.Println("x + 1 =", *result.Text)
		}
	}

	// A streamed run prints each line as the code writes it.
	stream, err := sandbox.Code.RunStream(ctx, meadow.CodeRunRequest{
		Language: meadow.CodeRunRequestLanguagePython,
		Code:     "import time\nfor i in range(3):\n    print(i, flush=True)\n    time.sleep(0.5)",
	})
	if err != nil {
		return err
	}
	defer stream.Close()
	for stream.Next() {
		if ev := stream.Event(); ev.Event == "stdout" {
			fmt.Print(ev.Text)
		}
	}
	return stream.Err()
}
