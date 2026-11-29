// Command genpointers post-processes internal/apigen/types.gen.go after
// oapi-codegen has written it:
//
//   - A nullable field of a type that only appears in responses becomes a
//     plain pointer (*T), or the slice or map itself, in place of
//     nullable.Nullable[T]. nil means the API sent null or left the field
//     out. Types reachable from a request body or parameters keep
//     nullable.Nullable[T], which a partial update needs to tell "left out"
//     from "set to null".
//   - The enum constant oapi-codegen writes for a null member of an enum
//     (named ...LessThanNil, with the value "<nil>") is dropped, with its
//     case in Valid. The field stays nullable.
//
// Usage: go run ./internal/genpointers <types.gen.go> <client.gen.go>
//
// The request types are the body and params types of the New...Request
// builders in client.gen.go, and every type they reach. The New...Webhook
// builders send a webhook, which a client only receives, so their payloads
// count as responses.
package main

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"strings"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: genpointers <types.gen.go> <client.gen.go>")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, "genpointers:", err)
		os.Exit(1)
	}
}

func run(typesPath, clientPath string) error {
	src, err := os.ReadFile(typesPath)
	if err != nil {
		return err
	}
	src = dropNullEnums(src)
	if bytes.Contains(src, []byte("LessThanNil")) {
		return errors.New("a null enum constant is left after the rewrite")
	}
	fset := token.NewFileSet()
	types, err := parser.ParseFile(fset, typesPath, src, parser.ParseComments)
	if err != nil {
		return err
	}
	client, err := parser.ParseFile(token.NewFileSet(), clientPath, nil, 0)
	if err != nil {
		return err
	}

	specs := map[string]*ast.TypeSpec{}
	for _, decl := range types.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.TYPE {
			for _, s := range gen.Specs {
				ts := s.(*ast.TypeSpec)
				specs[ts.Name.Name] = ts
			}
		}
	}

	// Roots: the parameter types of every New...Request builder.
	request := map[string]bool{}
	var visit func(name string)
	visit = func(name string) {
		if request[name] {
			return
		}
		ts, ok := specs[name]
		if !ok {
			return
		}
		request[name] = true
		typeNames(ts.Type, visit)
	}
	for _, decl := range client.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil {
			continue
		}
		name := strings.TrimSuffix(fn.Name.Name, "WithBody")
		if !strings.HasPrefix(name, "New") || !strings.HasSuffix(name, "Request") || strings.HasSuffix(name, "WebhookRequest") {
			continue
		}
		for _, field := range fn.Type.Params.List {
			typeNames(field.Type, visit)
		}
	}

	for name, ts := range specs {
		st, ok := ts.Type.(*ast.StructType)
		if !ok || request[name] {
			continue
		}
		for _, field := range st.Fields.List {
			if inner, ok := nullableOf(field.Type); ok {
				field.Type = plain(inner)
			}
		}
	}

	var buf bytes.Buffer
	if err := format.Node(&buf, fset, types); err != nil {
		return err
	}
	out, err := format.Source(buf.Bytes())
	if err != nil {
		return err
	}
	return os.WriteFile(typesPath, out, 0o644)
}

// typeNames calls visit with each type name expr refers to. Field names of
// a struct are not type names, so only field types are walked.
func typeNames(expr ast.Expr, visit func(string)) {
	switch t := expr.(type) {
	case *ast.Ident:
		visit(t.Name)
	case *ast.StarExpr:
		typeNames(t.X, visit)
	case *ast.ArrayType:
		typeNames(t.Elt, visit)
	case *ast.MapType:
		typeNames(t.Key, visit)
		typeNames(t.Value, visit)
	case *ast.IndexExpr:
		typeNames(t.X, visit)
		typeNames(t.Index, visit)
	case *ast.IndexListExpr:
		typeNames(t.X, visit)
		for _, i := range t.Indices {
			typeNames(i, visit)
		}
	case *ast.StructType:
		for _, f := range t.Fields.List {
			typeNames(f.Type, visit)
		}
	case *ast.SelectorExpr, *ast.InterfaceType, *ast.FuncType, *ast.ChanType:
		// Another package, or no named types of this file.
	}
}

// nullableOf returns T for nullable.Nullable[T].
func nullableOf(expr ast.Expr) (ast.Expr, bool) {
	idx, ok := expr.(*ast.IndexExpr)
	if !ok {
		return nil, false
	}
	sel, ok := idx.X.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Nullable" {
		return nil, false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || pkg.Name != "nullable" {
		return nil, false
	}
	return idx.Index, true
}

// plain is the type a nullable response field gets: a slice or a map is
// already nil for null, anything else becomes a pointer.
func plain(inner ast.Expr) ast.Expr {
	switch inner.(type) {
	case *ast.ArrayType, *ast.MapType:
		return inner
	}
	return &ast.StarExpr{X: inner}
}

// nullConst is a constant oapi-codegen writes for a null enum member, and
// nullCase is its case in Valid.
var (
	nullConst = regexp.MustCompile(`(?m)^\t(\w+LessThanNil)\s+\w+ = "<nil>"\n`)
	nullCase  = regexp.MustCompile(`(?m)^\tcase \w+LessThanNil:\n\t\treturn true\n`)
)

// dropNullEnums removes the "<nil>" constants and their cases from the
// source. gofmt then aligns what is left.
func dropNullEnums(src []byte) []byte {
	src = nullConst.ReplaceAll(src, nil)
	return nullCase.ReplaceAll(src, nil)
}
