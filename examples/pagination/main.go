// Command pagination lists every machine of the project, page by page.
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
	page, err := client.Machines.List(ctx, &meadow.ListMachinesParams{Limit: meadow.Ptr(50)})
	if err != nil {
		log.Fatal(err)
	}
	for machine, err := range page.All(ctx) {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(machine.ID, machine.Status)
	}
}
