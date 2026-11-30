package yamlx

import (
	"fmt"
	"io/fs"
	"strings"

	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/jsonschema"
)

// Problem is one thing wrong in a content file, located for the person or chatbot fixing it.
type Problem struct {
	File      string
	Line, Col int
	Path      string // dotted path within the file
	Code      string
	Message   string
}

func (p Problem) String() string {
	at := Where(p.File, p.Line, p.Col)
	if p.Path != "" {
		at += " " + p.Path
	}
	return at + ": " + p.Message
}

// Problems is an error listing every problem found, so one run shows all of them.
type Problems []Problem

func (ps Problems) Error() string {
	lines := make([]string, len(ps))
	for i, p := range ps {
		lines[i] = "- " + p.String()
	}
	return fmt.Sprintf("%d problem(s) in the content files:\n%s", len(ps), strings.Join(lines, "\n"))
}

// File is one YAML file read from a content tree: its name, bytes and generic decoding.
type File struct {
	Name  string
	Data  []byte
	Value any
}

// Locate turns issues with paths relative to this file into located problems.
func (f File) Locate(issues []httpx.Issue) Problems {
	out := make(Problems, len(issues))
	for i, iss := range issues {
		line, col, _ := Locate(f.Data, f.Value, iss.Path)
		out[i] = Problem{File: f.Name, Line: line, Col: col, Path: iss.Path, Code: iss.Code, Message: iss.Message}
	}
	return out
}

// Read reads name from fsys, checks it against the JSON Schema at schema (a path in schemas'
// tree) and then decodes it strictly into v. Every schema problem is returned, located.
func Read(fsys fs.FS, name string, schemas *jsonschema.Set, schema string, v any) (File, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return File{}, err
	}
	f := File{Name: name, Data: data}
	if f.Value, err = Generic(data); err != nil {
		return f, Problems{{File: name, Code: "syntax", Message: err.Error()}}
	}
	issues, err := schemas.Validate(schema, f.Value)
	if err != nil {
		return f, err
	}
	if len(issues) > 0 {
		return f, f.Locate(issues)
	}
	if err := Strict(data, v); err != nil {
		return f, Problems{{File: name, Code: "syntax", Message: err.Error()}}
	}
	return f, nil
}
