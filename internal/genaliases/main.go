// Command genaliases writes the exported aliases of the generated schema
// types, so the public package names them without exposing internal/apigen.
// Each enum type gets its own block of constants, typed, so go doc lists the
// values of an enum under its type.
//
// Usage: go run ./internal/genaliases <internal/apigen/types.gen.go> <out.go>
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
	"sort"
	"strings"
)

// renamed holds schema names that the hand-written layer uses for its own
// types. The alias takes the new name.
var renamed = map[string]string{
	"Sandbox":             "SandboxObject",
	"Error":               "ErrorBody",
	"ExecRequest_Command": "Command",
}

// Generated names the public package leaves out. The types stay in
// internal/apigen for the hand-written layer.
var (
	// responseBody matches types oapi-codegen makes for an inline response
	// schema, such as ListKeys200JSONResponseBodyObject. No public field
	// uses them.
	responseBody = regexp.MustCompile(`[0-9]{3}JSONResponseBody`)
	// unionMember matches the numbered members of a oneOf, such as
	// ExecRequestCommand0. Shell and Argv build a Command.
	unionMember = regexp.MustCompile(`[a-z][0-9]+$`)
)

// internalOnly holds generated types that no public signature names: the
// parameters of operations whose method takes each one as an argument or
// sets it itself, a request body a method builds from its arguments, and a
// response envelope the method unwraps. names_test.go fails when a public
// Params type is in no signature.
var internalOnly = map[string]string{
	"CreateKeyParams":                  "Keys.Create sets the Idempotency-Key",
	"RotateKeyParams":                  "Keys.Rotate sets the Idempotency-Key",
	"CreateProjectParams":              "Projects.Create sets the Idempotency-Key",
	"ExecInSandboxParams":              "the Exec methods set the Idempotency-Key",
	"UploadFileParams":                 "UploadFile takes the path",
	"DownloadFileParams":               "DownloadFile takes the path",
	"GetGenerationParams":              "Usage.GetGeneration takes the id",
	"StatFileParams":                   "Files.Stat takes the path",
	"MakeDirectoryParams":              "Files.Mkdir takes the path",
	"GenerationResponse":               "Usage.GetGeneration returns its Data",
	"ProviderKeyOrder":                 "ProviderKeys.Reorder takes the names",
	"UnmountSandboxSnapshotParams":     "Sandboxes.Unmount takes the path",
	"ListProviderTemplateTagsParams":   "ProviderTemplates.ListTags takes the template",
	"DownloadSandboxSidecarFileParams": "Sidecars.ReadFile takes the path",
	"UploadSandboxSidecarFileParams":   "Sidecars.WriteFile takes the path",
}

// hidden reports whether the public package leaves a generated type out:
// the inline response schemas, the request body aliases (each is the same
// type as a named schema, such as KeyCreate), the numbered union members,
// the named error responses, which are all the same type as Error
// (ErrorBody here), and the types in internalOnly.
func hidden(s *ast.TypeSpec) bool {
	name := s.Name.Name
	if _, ok := internalOnly[name]; ok {
		return true
	}
	if responseBody.MatchString(name) || unionMember.MatchString(name) ||
		strings.HasSuffix(name, "JSONRequestBody") || strings.HasSuffix(name, "JSONBody") {
		return true
	}
	ident, ok := s.Type.(*ast.Ident)
	return s.Assign.IsValid() && ok && ident.Name == "Error"
}

// boilerplate matches the comments oapi-codegen writes when the schema has no
// description, such as "defines model for Budget.". They say nothing the
// type's name does not.
var boilerplate = regexp.MustCompile(`^defines (model|parameters|body) for \S+( for application/json ContentType)?\.$`)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: genaliases <types.gen.go> <out.go>")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, "genaliases:", err)
		os.Exit(1)
	}
}

// schema is what the generated file says about one exported type.
type schema struct {
	doc    string
	consts []string
}

func run(in, out string) error {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, in, nil, parser.ParseComments)
	if err != nil {
		return err
	}
	types := map[string]*schema{}
	skipped := map[string]bool{}
	var constTypes []struct{ name, typ string }
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gen.Specs {
			switch s := spec.(type) {
			case *ast.TypeSpec:
				switch {
				case !s.Name.IsExported():
				case hidden(s):
					skipped[s.Name.Name] = true
				default:
					types[s.Name.Name] = &schema{doc: docText(s.Name.Name, s.Doc, gen.Doc)}
				}
			case *ast.ValueSpec:
				if gen.Tok != token.CONST {
					continue
				}
				typ, ok := s.Type.(*ast.Ident)
				if !ok {
					return errors.New("a constant has no named type")
				}
				for _, n := range s.Names {
					if n.IsExported() {
						constTypes = append(constTypes, struct{ name, typ string }{n.Name, typ.Name})
					}
				}
			}
		}
	}
	for _, c := range constTypes {
		if skipped[c.typ] {
			continue
		}
		t, ok := types[c.typ]
		if !ok {
			return errors.New("a constant has a type that is not exported")
		}
		t.consts = append(t.consts, c.name)
	}
	names := make([]string, 0, len(types))
	for name := range types {
		names = append(names, name)
	}
	sort.Strings(names)

	var b bytes.Buffer
	b.WriteString("// Code generated by internal/genaliases from internal/apigen/types.gen.go. DO NOT EDIT.\n\n")
	b.WriteString("package meadow\n\nimport \"github.com/polymath-ai-labs/meadow-go/internal/apigen\"\n\n")
	for _, name := range names {
		t := types[name]
		public := publicName(name)
		fmt.Fprintf(&b, "%s\ntype %s = apigen.%s\n\n", comment(summary(name, public, len(t.consts) > 0), t.doc), public, name)
		if len(t.consts) == 0 {
			continue
		}
		sort.Strings(t.consts)
		fmt.Fprintf(&b, "// The values of %s.\nconst (\n", public)
		for _, c := range t.consts {
			fmt.Fprintf(&b, "\t%s %s = apigen.%s\n", c, public, c)
		}
		b.WriteString(")\n\n")
	}
	src, err := format.Source(b.Bytes())
	if err != nil {
		return err
	}
	return os.WriteFile(out, src, 0o644)
}

func publicName(name string) string {
	if r, ok := renamed[name]; ok {
		return r
	}
	return name
}

// summary is the first sentence of an alias's comment: what kind of API type
// it is. The operation names are the operation ids of openapi.yaml.
func summary(name, public string, enum bool) string {
	switch {
	case strings.HasSuffix(name, "Params") && !enum:
		return public + " holds the query and header parameters of " + operation(name, "Params") + "."
	case enum:
		return public + " is a Meadow API enum."
	case public != name:
		return public + " is the Meadow API schema " + name + "."
	default:
		return public + " is a Meadow API schema."
	}
}

// operation is the operation id that a generated name is built from:
// CreateKeyJSONRequestBody is createKey.
func operation(name, suffix string) string {
	op := strings.TrimSuffix(name, suffix)
	return strings.ToLower(op[:1]) + op[1:]
}

// docText is the schema's own description, with its paragraphs and lists,
// or "" when oapi-codegen wrote only its boilerplate.
func docText(name string, groups ...*ast.CommentGroup) string {
	for _, g := range groups {
		if g == nil {
			continue
		}
		text := strings.TrimSpace(strings.TrimPrefix(g.Text(), name+" "))
		if text == "" || boilerplate.MatchString(text) {
			return ""
		}
		return indentFirstItem(strings.ToUpper(text[:1]) + text[1:])
	}
	return ""
}

// listItem matches the start of a list item in a doc comment.
var listItem = regexp.MustCompile(`^([-*+•]|[0-9]+[.)]) `)

// indentFirstItem indents a description that starts with a list item.
// oapi-codegen writes the first item after the type's name and gofmt indents
// the others, so once the name is gone the first item sits at the margin,
// where go doc reads it as a paragraph. It takes the indent of the next
// item, or two spaces.
func indentFirstItem(text string) string {
	first, rest, _ := strings.Cut(text, "\n")
	if !listItem.MatchString(first) {
		return text
	}
	indent := "  "
	for _, line := range strings.Split(rest, "\n") {
		trimmed := strings.TrimLeft(line, " \t")
		if trimmed != line && listItem.MatchString(trimmed) {
			indent = line[:len(line)-len(trimmed)]
			break
		}
	}
	if rest == "" {
		return indent + first
	}
	return indent + first + "\n" + rest
}

// comment writes the summary as a wrapped first paragraph, then the schema's
// description as it is. go/format then lays out its lists.
func comment(summary, doc string) string {
	var lines []string
	line := "//"
	for _, word := range strings.Fields(summary) {
		if len(line)+1+len(word) > 80 && line != "//" {
			lines = append(lines, line)
			line = "//"
		}
		line += " " + word
	}
	lines = append(lines, line)
	if doc != "" {
		lines = append(lines, "//")
		for _, l := range strings.Split(doc, "\n") {
			lines = append(lines, strings.TrimRight("// "+l, " "))
		}
	}
	return strings.Join(lines, "\n")
}
