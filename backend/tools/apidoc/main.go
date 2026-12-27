// Command apidoc writes API.md from the OpenAPI document. Run it from backend: go run ./tools/apidoc
package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/pradiptac/socman/backend/api"
)

const target = "../API.md"

//go:embed intro.md
var intro string

type document struct {
	Tags       []tag
	Paths      yaml.Node // A node, since the order of the document is worth keeping.
	Components struct {
		Schemas    map[string]schema
		Parameters map[string]parameter
	}
}

type tag struct{ Name, Description string }

type parameter struct {
	Ref      string `yaml:"$ref"`
	Name, In string
	Required bool
}

type schema struct {
	Ref        string `yaml:"$ref"`
	Type       yaml.Node
	Items      *schema
	Required   []string
	Properties yaml.Node
}

type content map[string]struct{ Schema schema }

type operation struct {
	Tags        []string
	Summary     string
	Description string
	Access      string `yaml:"x-access"`
	Permission  string `yaml:"x-permission"`
	InClub      string `yaml:"x-club-permission"`
	Parameters  []parameter
	RequestBody struct{ Content content } `yaml:"requestBody"`
	Responses   map[string]struct{ Content content }
}

var access = map[string]string{
	"public":         "Everybody",
	"half_signed_in": "Signed in, second step not needed yet",
	"signed_in":      "Everybody who is signed in",
	"device":         "A connected device",
}

func main() {
	out, err := write(api.OpenAPI)
	if err == nil {
		err = os.WriteFile(target, out, 0o644) //nolint:gosec // A document for everybody.
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func write(source []byte) ([]byte, error) {
	var doc document
	if err := yaml.Unmarshal(source, &doc); err != nil {
		return nil, err
	}
	rows := map[string][]string{}
	count := 0
	for i := 0; i < len(doc.Paths.Content); i += 2 {
		address, item := doc.Paths.Content[i].Value, doc.Paths.Content[i+1]
		for j := 0; j < len(item.Content); j += 2 {
			method := item.Content[j].Value
			if method == "parameters" {
				continue // Those of the address, which shows them.
			}
			var op operation
			if err := item.Content[j+1].Decode(&op); err != nil {
				return nil, fmt.Errorf("%s %s: %w", method, address, err)
			}
			if len(op.Tags) != 1 {
				return nil, fmt.Errorf("%s %s needs one tag", method, address)
			}
			what := op.Summary
			if op.Description != "" {
				what += ". " + strings.TrimSuffix(op.Description, ".")
			}
			rows[op.Tags[0]] = append(rows[op.Tags[0]], fmt.Sprintf("| `%s %s` | %s | %s | %s | %s |\n",
				strings.ToUpper(method), address, cell(what), doc.sends(op), answer(op), who(op)))
			count++
		}
	}

	var out bytes.Buffer
	fmt.Fprintf(&out, "%s\n## Areas\n\n%d calls.\n\n| Area | What it holds | Calls |\n|---|---|---|\n", intro, count)
	for _, t := range doc.Tags {
		fmt.Fprintf(&out, "| [%s](#%s) | %s | %d |\n", t.Name, anchor(t.Name), cell(t.Description), len(rows[t.Name]))
	}
	for _, t := range doc.Tags {
		fmt.Fprintf(&out, "\n## %s\n\n%s.\n\n| Call | What it does | Send | Answer | Who |\n|---|---|---|---|---|\n%s",
			t.Name, strings.TrimSuffix(t.Description, "."), strings.Join(rows[t.Name], ""))
		delete(rows, t.Name)
	}
	for name := range rows {
		return nil, fmt.Errorf("the tag %q is not in the list of tags", name)
	}
	return out.Bytes(), nil
}

// anchor is how GitHub names a heading in links.
func anchor(heading string) string {
	return strings.ReplaceAll(strings.ToLower(heading), " ", "-")
}

func cell(text string) string {
	return strings.ReplaceAll(strings.Join(strings.Fields(text), " "), "|", `\|`)
}

func who(op operation) string {
	if op.Access != "permitted" {
		return access[op.Access]
	}
	if op.InClub != "" {
		return fmt.Sprintf("`%s`, in a club `%s`", op.Permission, op.InClub)
	}
	return "`" + op.Permission + "`"
}

func (d *document) sends(op operation) string {
	var body, query []string
	for _, c := range op.RequestBody.Content {
		s := c.Schema
		if s.Ref != "" {
			s = d.Components.Schemas[path.Base(s.Ref)]
		}
		for i := 0; i < len(s.Properties.Content); i += 2 {
			name := s.Properties.Content[i].Value
			body = append(body, optional(name, slices.Contains(s.Required, name)))
		}
	}
	for _, p := range op.Parameters {
		if p.Ref != "" {
			p = d.Components.Parameters[path.Base(p.Ref)]
		}
		if p.In == "query" {
			query = append(query, optional(p.Name, p.Required))
		}
	}
	text := strings.Join(body, ", ")
	if len(query) > 0 {
		text = strings.TrimSpace(text + " ?" + strings.Join(query, ", "))
	}
	return text
}

func optional(name string, required bool) string {
	if required {
		return name
	}
	return "(" + name + ")"
}

// answer names what lies under "data" in the answer of a success.
func answer(op operation) string {
	for _, status := range []string{"200", "201", "202"} {
		for kind, c := range op.Responses[status].Content {
			if kind != "application/json" {
				return kind
			}
			for i := 0; i < len(c.Schema.Properties.Content); i += 2 {
				if c.Schema.Properties.Content[i].Value != "data" {
					continue
				}
				var data schema
				if c.Schema.Properties.Content[i+1].Decode(&data) != nil {
					return ""
				}
				if data.Items != nil {
					return strings.TrimSpace(path.Base("/"+data.Items.Ref) + " list")
				}
				if data.Ref != "" {
					return path.Base(data.Ref)
				}
				var names []string
				for j := 0; j < len(data.Properties.Content); j += 2 {
					names = append(names, data.Properties.Content[j].Value)
				}
				return strings.Join(names, ", ")
			}
		}
	}
	return ""
}
