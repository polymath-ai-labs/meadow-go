package main

import (
	"go/ast"
	doccomment "go/doc/comment"
	"go/format"
	"go/parser"
	"go/token"
	"testing"
)

// apigenStatus is how oapi-codegen writes an enum whose description is a
// list: the first item follows the type's name, and gofmt indents the rest.
const apigenStatus = `package apigen

// MachineStatus - ` + "`creating`" + `: accepted.
//   - ` + "`running`" + `: ready for exec.
//   - ` + "`terminated`" + `: ended by delete, by the idle timeout, or by
//     the provider.
type MachineStatus string
`

// TestDocListKeepsEveryItem checks that a schema description that is a list
// comes out as one list in the alias's doc comment, with the first item at
// the same level as the others.
func TestDocListKeepsEveryItem(t *testing.T) {
	doc := docText("MachineStatus", typeDoc(t, apigenStatus))
	src, err := format.Source([]byte("package meadow\n\n" + comment(summary("MachineStatus", "MachineStatus", true), doc) + "\ntype MachineStatus = string\n"))
	if err != nil {
		t.Fatal(err)
	}
	var p doccomment.Parser
	blocks := p.Parse(typeDoc(t, string(src)).Text()).Content
	if len(blocks) != 2 {
		t.Fatalf("got %d blocks, want a paragraph and a list:\n%s", len(blocks), src)
	}
	list, ok := blocks[1].(*doccomment.List)
	if !ok || len(list.Items) != 3 {
		t.Fatalf("the description is not one list of 3 items:\n%s", src)
	}
	for i, item := range list.Items {
		if len(item.Content) != 1 {
			t.Fatalf("item %d holds %d blocks, want 1:\n%s", i, len(item.Content), src)
		}
	}
}

// typeDoc returns the doc comment of the one type in src.
func typeDoc(t *testing.T, src string) *ast.CommentGroup {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "x.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.TYPE {
			return g.Doc
		}
	}
	t.Fatal("no type in src")
	return nil
}
