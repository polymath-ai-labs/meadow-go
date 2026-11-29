// Command pagination lists every sandbox of the project, page by page.
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/polymath-ai-labs/meadow-go"
)

func main() {
	ctx := context.Background()
	client, err := meadow.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	page, err := client.Sandboxes.List(ctx, &meadow.ListSandboxesParams{Limit: meadow.Ptr(50)})
	if err != nil {
		log.Fatal(err)
	}
	for sandbox, err := range page.All(ctx) {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(sandbox.ID, sandbox.Status)
	}
}
