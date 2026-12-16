package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

type model struct {
	name string
	doc  string
}

type models struct {
	types  []model
	consts []string
	// byKey resolves a schema name regardless of how it was normalised.
	byKey map[string]string
}

func readModels(path string) (*models, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)

	if err != nil {
		return nil, err
	}

	m := &models{byKey: map[string]string{}}

	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)

		if !ok {
			continue
		}

		for _, spec := range gen.Specs {
			switch s := spec.(type) {
			case *ast.TypeSpec:
				if strings.HasSuffix(s.Name.Name, "JSONRequestBody") {
					continue
				}

				m.types = append(m.types, model{name: s.Name.Name, doc: gen.Doc.Text()})
				m.byKey[modelKey(s.Name.Name)] = s.Name.Name
			case *ast.ValueSpec:
				if gen.Tok == token.CONST {
					m.consts = append(m.consts, s.Names[0].Name)
				}
			}
		}
	}

	return m, nil
}

func modelKey(name string) string {
	return strings.ToLower(strings.ReplaceAll(name, "_", ""))
}

func (m *models) resolve(schemaName string) (string, error) {
	name, ok := m.byKey[modelKey(schemaName)]

	if !ok {
		return "", fmt.Errorf("no model for schema %q", schemaName)
	}

	return name, nil
}

// aliases re-exports the internal models from the public package.
func (m *models) aliases(pkg string) string {
	var b strings.Builder

	fmt.Fprintf(&b, "package %s\n\nimport gen %q\n\n", pkg, modulePath+"/internal/gen/"+pkg)

	for _, t := range m.types {
		b.WriteString(comment(t.doc))
		fmt.Fprintf(&b, "type %s = gen.%s\n\n", t.name, t.name)
	}

	if len(m.consts) == 0 {
		return b.String()
	}

	b.WriteString("// Enum values.\nconst (\n")

	for _, c := range m.consts {
		fmt.Fprintf(&b, "%s = gen.%s\n", c, c)
	}

	b.WriteString(")\n")

	return b.String()
}

func comment(text string) string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r", ""))

	if text == "" {
		return ""
	}

	var b strings.Builder

	for _, line := range strings.Split(text, "\n") {
		b.WriteString(strings.TrimRight("// "+strings.TrimSpace(line), " ") + "\n")
	}

	return b.String()
}
