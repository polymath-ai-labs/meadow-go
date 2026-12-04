package meadow

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// generatedName matches the parts of a generated name that say how it was
// made rather than what it is: a status code (ListKeys200JSONResponseBody),
// a request body suffix, a union member number (ExecRequestCommand0), or
// the underscore of a oneOf type (ExecRequest_Command).
var generatedName = regexp.MustCompile(`[0-9]{3}JSON|JSONRequestBody$|JSONBody$|[a-z][0-9]+$|_`)

// TestPublicGeneratedNames reads the exported aliases in types.gen.go. No
// number, and every enum value starts with its type's name.
func TestPublicGeneratedNames(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "types.gen.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	types := 0
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gen.Specs {
			switch s := spec.(type) {
			case *ast.TypeSpec:
				types++
				if generatedName.MatchString(s.Name.Name) {
					t.Errorf("public type %s has a generated name", s.Name.Name)
				}
			case *ast.ValueSpec:
				typ, ok := s.Type.(*ast.Ident)
				if !ok {
					t.Errorf("constant %s has no named type", s.Names[0].Name)
					continue
				}
				for _, n := range s.Names {
					if !strings.HasPrefix(n.Name, typ.Name) {
						t.Errorf("enum value %s does not start with its type %s", n.Name, typ.Name)
					}
				}
			}
		}
	}
	if types == 0 {
		t.Fatal("types.gen.go declares no types")
	}
}

// TestGeneratedFieldTypes checks that no generated field is a float32 (money
// and usage figures need float64) or a type from oapi-codegen's runtime
// package (dates and emails are strings).
func TestGeneratedFieldTypes(t *testing.T) {
	data, err := os.ReadFile("internal/apigen/types.gen.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"float32", "openapi_types."} {
		if strings.Contains(string(data), bad) {
			t.Errorf("internal/apigen/types.gen.go uses %s", bad)
		}
	}
}

// TestGeneratedMethodNames checks the methods of the generated types, which
// the public aliases carry: a union's accessors are named after its branch
// types (FromShellCommand), never after a branch number.
func TestGeneratedMethodNames(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "internal/apigen/types.gen.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Recv != nil && fn.Name.IsExported() && generatedName.MatchString(fn.Name.Name) {
			t.Errorf("generated method %s has a generated name", fn.Name.Name)
		}
	}
}

// TestEveryPublicParamsTypeIsTaken checks that each Params type in
// types.gen.go is a parameter of an exported function. A Params type no
// method takes belongs in internalOnly in internal/genaliases.
func TestEveryPublicParamsTypeIsTaken(t *testing.T) {
	fset := token.NewFileSet()
	taken := map[string]bool{}
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		name := f.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == "types.gen.go" {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !fn.Name.IsExported() {
				continue
			}
			ast.Inspect(fn.Type, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok {
					taken[id.Name] = true
				}
				return true
			})
		}
	}
	file, err := parser.ParseFile(fset, "types.gen.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gen.Specs {
			if s, ok := spec.(*ast.TypeSpec); ok && strings.HasSuffix(s.Name.Name, "Params") && !taken[s.Name.Name] && !pendingParams(s.Name.Name) {
				t.Errorf("public %s is a parameter of no exported function", s.Name.Name)
			}
		}
	}
}

// TestOverlayBranchesMatchTheSpec checks the schemas that
// internal/apigen/overlay.yaml repeats as components against openapi.yaml,
// so a new enum value, branch or field in the spec fails here until the
// overlay has it too.
func TestOverlayBranchesMatchTheSpec(t *testing.T) {
	data, err := os.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]overlaySchema `yaml:"properties"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
	}
	branches := func(schema, prop string) []overlaySchema {
		return spec.Components.Schemas[schema].Properties[prop].OneOf
	}
	command := branches("ExecRequest", "command")
	if len(command) != 2 || command[0].Type != "string" || command[1].Type != "array" || command[1].Items.Type != "string" {
		t.Errorf("ExecRequest.command is no longer a string or an array of strings: %+v", command)
	}
	models := spec.Components.Schemas["ProjectWrite"].Properties["routing"].Properties["models"].AllOf
	if len(models) != 2 || models[0].Ref != "#/components/schemas/ModelRouting" || len(models[1].Properties) != 1 ||
		models[1].Properties["per_model"].Type != "object" {
		t.Errorf("ProjectWrite.routing.models is no longer ModelRouting and per_model: %+v", models)
	}
	sort := branches("ModelRouting", "sort")
	if len(sort) != 2 || sort[0].Type != "string" || sort[1].Type != "object" || len(sort[1].Properties) != 2 {
		t.Fatalf("ModelRouting.sort is no longer a key or a {by, partition} object: %+v", sort)
	}
	by := []string{string(ModelRoutingSortByPrice), string(ModelRoutingSortByThroughput),
		string(ModelRoutingSortByLatency), string(ModelRoutingSortByExacto)}
	partition := []string{string(ModelRoutingSortPartitionModel), string(ModelRoutingSortPartitionNone)}
	for _, tc := range []struct {
		where     string
		spec, got []string
	}{
		{"sort", sort[0].Enum, by},
		{"sort.by", sort[1].Properties["by"].Enum, by},
		{"sort.partition", sort[1].Properties["partition"].Enum, partition},
	} {
		if !reflect.DeepEqual(tc.spec, tc.got) {
			t.Errorf("ModelRouting.%s: openapi.yaml has %v, the overlay %v", tc.where, tc.spec, tc.got)
		}
	}
}

type overlaySchema struct {
	Ref        string                   `yaml:"$ref"`
	AllOf      []overlaySchema          `yaml:"allOf"`
	Type       any                      `yaml:"type"` // a name, or a list of names
	Enum       []string                 `yaml:"enum"`
	Items      *overlaySchema           `yaml:"items"`
	OneOf      []overlaySchema          `yaml:"oneOf"`
	Properties map[string]overlaySchema `yaml:"properties"`
}

// pendingParams reports whether name is the Params type of an operation in
// notYetCovered, which has no method to take it yet.
func pendingParams(name string) bool {
	op := strings.ToLower(strings.TrimSuffix(name, "Params"))
	for id := range notYetCovered {
		if strings.ToLower(id) == op {
			return true
		}
	}
	return false
}
