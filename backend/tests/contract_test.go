package tests

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/pradiptac/socman/backend/api"
)

func apiUser() *url.Userinfo { return url.UserPassword(apiLogin, secret) }

func nextCursor(r response) string {
	r.t.Helper()
	var out struct {
		Meta struct {
			NextCursor string `json:"next_cursor"`
		}
	}
	must(r.t, json.Unmarshal(r.body, &out))
	return out.Meta.NextCursor
}

// TestContractMatchesRoutes compares the document with the code in both directions, including who may
// call each operation.
func TestContractMatchesRoutes(t *testing.T) {
	t.Parallel()
	var doc struct {
		Paths map[string]map[string]yaml.Node
	}
	must(t, yaml.Unmarshal(api.OpenAPI, &doc))
	documented := map[string]string{}
	for path, item := range doc.Paths {
		for method, node := range item {
			if method == "parameters" {
				continue
			}
			var op struct {
				Access     string `yaml:"x-access"`
				Permission string `yaml:"x-permission"`
				InClub     string `yaml:"x-club-permission"`
			}
			must(t, node.Decode(&op))
			documented[strings.ToUpper(method)+" "+path] = strings.TrimSpace(op.Access + " " + op.Permission + " " + op.InClub)
		}
	}
	e := newEnv(t)
	for _, r := range e.server.Routes() {
		name, want := r.Method+" "+r.Path, strings.TrimSpace(r.Access.String()+" "+r.Permission+" "+r.InClub)
		if got, ok := documented[name]; !ok {
			t.Errorf("%s is not documented", name)
		} else if got != want {
			t.Errorf("%s is documented as %q, but the code says %q", name, got, want)
		}
		delete(documented, name)
	}
	for name := range documented {
		t.Errorf("%s is documented but does not exist", name)
	}
}

// TestSystemTransactionsAreRare keeps the way around tenant isolation out of business modules. Think
// twice before adding a package here: see ADR-0002.
func TestSystemTransactionsAreRare(t *testing.T) {
	t.Parallel()
	allowed := []string{
		"cmd/migrate", "cmd/worker", "tools/loadtest",
		"internal/authorization", "internal/devseed", "internal/identity", "internal/integration/deviceauth", "internal/security/gatecode", "internal/finance/billlink", "internal/letter/lettercheck", "internal/mydata", "internal/server", "internal/tenancy",
		// The platform's own business with its customers, and support, which crosses into an account that agreed.
		"internal/installation", "internal/auditcopy", "internal/datacheck", "internal/recovery", "internal/subscription", "internal/support",
		"internal/platform/database", "internal/platform/outbox",
	}
	files := token.NewFileSet()
	must(t, filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(files, path, nil, 0)
		if err != nil {
			return err
		}
		dir, _ := filepath.Rel("..", filepath.Dir(path))
		ast.Inspect(f, func(n ast.Node) bool {
			if s, ok := n.(*ast.SelectorExpr); ok && (s.Sel.Name == "SystemTx" || s.Sel.Name == "SystemLookupTx") && !slices.Contains(allowed, filepath.ToSlash(dir)) {
				t.Errorf("%s uses %s", files.Position(n.Pos()), s.Sel.Name)
			}
			return true
		})
		return nil
	}))
}
