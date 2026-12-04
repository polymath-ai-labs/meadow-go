package meadow

import (
	"encoding/json"
	"os"
	"sort"
	"testing"

	"go.yaml.in/yaml/v3"
)

// specExample returns the example response of an operation in openapi.yaml:
// the example called name, or the first by name when name is "". A JSON
// example comes back as its JSON text, and a text example as it is.
func specExample(t *testing.T, method, path, status, contentType, name string) string {
	t.Helper()
	raw, err := os.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var spec map[string]any
	if err := yaml.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	node := any(spec)
	for _, key := range []string{"paths", path, method, "responses", status, "content", contentType, "examples"} {
		m, _ := node.(map[string]any)
		node = m[key]
	}
	examples, _ := node.(map[string]any)
	if name == "" {
		names := make([]string, 0, len(examples))
		for n := range examples {
			names = append(names, n)
		}
		sort.Strings(names)
		if len(names) == 0 {
			t.Fatalf("openapi.yaml has no %s example of %s %s %s", contentType, method, path, status)
		}
		name = names[0]
	}
	example, ok := examples[name].(map[string]any)
	if !ok {
		t.Fatalf("openapi.yaml has no example %q of %s %s %s", name, method, path, status)
	}
	if text, ok := example["value"].(string); ok {
		return text
	}
	out, err := json.Marshal(example["value"])
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
