package meadow

import (
	"os"
	"strings"
	"testing"
)

func readmeQuickstart(t *testing.T) string {
	t.Helper()
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	_, after, ok := strings.Cut(string(readme), "\n## Quickstart\n")
	if !ok {
		t.Fatal("README.md has no ## Quickstart section")
	}
	_, block, ok := strings.Cut(after, "```go\n")
	if !ok {
		t.Fatal("the Quickstart section has no go block")
	}
	code, _, ok := strings.Cut(block, "```")
	if !ok {
		t.Fatal("the go block of the Quickstart is not closed")
	}
	return code
}

func TestReadmeQuickstartIsTheExample(t *testing.T) {
	example, err := os.ReadFile("examples/quickstart/main.go")
	if err != nil {
		t.Fatal(err)
	}
	if readmeQuickstart(t) != string(example) {
		t.Fatal("the README Quickstart differs from examples/quickstart/main.go; copy one to the other")
	}
}
