package meadow

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"strings"
	"testing"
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
			if s, ok := spec.(*ast.TypeSpec); ok && strings.HasSuffix(s.Name.Name, "Params") && !taken[s.Name.Name] {
				t.Errorf("public %s is a parameter of no exported function", s.Name.Name)
			}
		}
	}
}
