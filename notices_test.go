package meadow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The notices file sits at the module root, beside go.mod, so the module zip
// that the Go proxy serves includes it.
func TestThirdPartyNoticesShipWithTheModule(t *testing.T) {
	notices, err := os.ReadFile("THIRD_PARTY_NOTICES.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"oapi-codegen", "Apache License", "Version 2.0", "github.com/oapi-codegen/runtime", "github.com/oapi-codegen/nullable", "github.com/google/uuid", "github.com/apapsch/go-jsonmerge"} {
		if !strings.Contains(string(notices), want) {
			t.Errorf("THIRD_PARTY_NOTICES.md does not name %q", want)
		}
	}
	if _, err := os.Stat("go.mod"); err != nil {
		t.Fatal("the notices file is not at the module root")
	}
	if matches, _ := filepath.Glob(filepath.Join("*", "go.mod")); len(matches) != 0 {
		t.Fatalf("a nested module would split the module zip: %v", matches)
	}
	gomod, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	for _, dep := range []string{"github.com/oapi-codegen/runtime", "github.com/oapi-codegen/nullable", "github.com/google/uuid", "github.com/apapsch/go-jsonmerge", "go.yaml.in/yaml/v3"} {
		if strings.Contains(string(gomod), dep) != strings.Contains(string(notices), dep) {
			t.Errorf("go.mod and THIRD_PARTY_NOTICES.md disagree about %s", dep)
		}
	}
}
