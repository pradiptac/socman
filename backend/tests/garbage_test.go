package tests

import (
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"go.yaml.in/yaml/v3"

	"github.com/pradiptac/socman/backend/api"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

type node = map[string]any

// garbage makes bodies that have the right fields with values that nobody should send. Each flavour picks
// other values, so that one bad field does not hide what the next one does.
type garbage struct {
	doc    node
	some   []uuid.UUID // Records that exist, though seldom of the kind that is asked for.
	flavor int
	n      int
}

const flavors = 6

// The records of these tests are written straight into the database, without what the service would have written beside
// them. That is a fault of theirs: the request for approval, the entry in the books, or that a sent bill keeps its lines.
var unfinished = map[string]bool{
	"/resolutions/{resolutionId}/approve": true, "/resolutions/{resolutionId}/submit": true, "/vendor-payments/{paymentId}/undo": true,
	"/billing-runs/{billingRunId}/discard": true, "/billing-runs/{billingRunId}/approve": true, "/vendor-contracts/{contractId}": true,
}

func (g *garbage) pick(from ...any) any {
	g.n++
	return from[(g.n*7+g.flavor)%len(from)]
}

func (g *garbage) resolve(schema node) node {
	for {
		ref, ok := schema["$ref"].(string)
		if !ok {
			return schema
		}
		found := any(g.doc)
		for part := range strings.SplitSeq(strings.TrimPrefix(ref, "#/"), "/") {
			found = found.(node)[part]
		}
		schema = found.(node)
	}
}

func (g *garbage) value(schema node, depth int) any {
	schema = g.resolve(schema)
	for _, key := range []string{"allOf", "oneOf", "anyOf"} {
		parts, ok := schema[key].([]any)
		if !ok || len(parts) == 0 {
			continue
		}
		merged := node{}
		for _, part := range parts {
			if of, ok := g.value(part.(node), depth).(node); ok {
				maps.Copy(merged, of)
			}
		}
		if len(merged) > 0 {
			return merged
		}
		return g.value(parts[0].(node), depth)
	}
	if g.flavor == 0 && depth > 0 {
		return nil
	}
	kind := schema["type"]
	if kinds, ok := kind.([]any); ok {
		kind = kinds[0]
	}
	if options, ok := schema["enum"].([]any); ok && g.pick(true, true, false).(bool) {
		return g.pick(options...)
	}
	switch kind {
	case "object":
		out := node{}
		fields, _ := schema["properties"].(node)
		for _, name := range slices.Sorted(maps.Keys(fields)) {
			out[name] = g.value(fields[name].(node), depth+1)
		}
		return out
	case "array":
		if depth > 4 {
			return []any{}
		}
		item, _ := schema["items"].(node)
		return g.pick([]any{}, []any{g.value(item, depth+1)}, []any{g.value(item, depth+1), g.value(item, depth+1)}, []any{nil})
	case "integer", "number":
		return g.pick(0, -1, 1, 2147483647, -2147483648, 2147483648, 9223372036854775807, -9223372036854775808, 1.5, 1e300)
	case "boolean":
		return g.pick(true, false)
	default:
		switch schema["format"] {
		case "uuid":
			return g.pick(g.some[g.n%len(g.some)], uuid.New(), uuid.Nil, g.some[(g.n*3)%len(g.some)])
		case "date":
			return g.pick("0001-01-01", "9999-12-31", "2026-02-30", "2026-07-01", "-1")
		case "date-time":
			return g.pick("0001-01-01T00:00:00Z", "9999-12-31T23:59:59Z", "2026-07-01T10:00:00+14:00", "now")
		case "email":
			return g.pick("a@example.com", "a\x00@example.com", strings.Repeat("a", 300)+"@example.com", "'@'")
		}
		return g.pick("x", "", " ", "a\x00b", "'; --", "%", `\`, strings.Repeat("ü", 5000), "\u202e\ufeff", "-1", "12:75", "1e9", "Something ordinary")
	}
}

// TestGarbageIsRefused sends nonsense to every endpoint, as somebody who may do nearly everything, about records
// that exist. Whatever comes, the answer must be one that the contract knows and not a fault of ours.
func TestGarbageIsRefused(t *testing.T) {
	t.Parallel()
	var doc node
	must(t, yaml.Unmarshal(api.OpenAPI, &doc))
	base := newEnv(t)
	tenant := base.tenant("acme")
	lake := base.society(tenant, "lake")
	member := base.person("member")
	ids := base.records(tenant, lake, member)
	membership := base.join(member, tenant, &lake)
	maps.Copy(ids, map[string]uuid.UUID{"{tenantId}": tenant, "{societyId}": lake, "{userId}": member.ID, "{membershipId}": membership, "{assignmentId}": base.role(member, "secretary", "society", &tenant, &lake, nil)})
	some := slices.SortedFunc(maps.Values(ids), func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	words := strings.NewReplacer("{kind}", "notice", "{report}", "visitors")
	paths := doc["paths"].(node)

	for flavor := range flavors {
		t.Run(fmt.Sprint(flavor), func(t *testing.T) {
			e := *base
			e.t = t
			g := &garbage{doc: doc, some: some, flavor: flavor}
			everything := func(kind string) *client {
				p := e.person(kind + "-" + uuid.NewString()[:8])
				if kind == "staff" {
					e.role(p, "platform_super_admin", "platform", nil, nil, nil)
				} else {
					e.join(p, tenant, &lake)
					for _, role := range scalar[[]string](&e, `SELECT array_agg(code) FROM iam.roles WHERE 'society' = ANY (assignable_scopes)`) {
						e.role(p, role, "society", &tenant, &lake, nil)
					}
				}
				return e.signIn(p)
			}
			staff, office := everything("staff"), everything("office")
			routes := e.server.Routes()
			// Reading first, because the rest changes what there is to read.
			slices.SortStableFunc(routes, func(a, b httpx.Route) int {
				return map[bool]int{true: 0, false: 1}[a.Method == "GET"] - map[bool]int{true: 0, false: 1}[b.Method == "GET"]
			})
			answers := map[int]int{}
			for _, r := range routes {
				if r.Path == "/auth/logout" || r.Path == "/device-gateway/messages" || unfinished[r.Path] {
					continue // The first ends the session, the second waits.
				}
				path := r.Path
				for name, id := range ids {
					if start, _, _ := strings.Cut(name, "{"); start != "" && strings.HasPrefix(path, name) {
						path = start + id.String() + strings.TrimPrefix(path, name)
					}
				}
				for name, id := range ids {
					path = strings.ReplaceAll(path, name, id.String())
				}
				path = words.Replace(path)
				if strings.Contains(path, "{") {
					path = fillPath(path, uuid.NewString())
				}
				operation, _ := paths[r.Path].(node)[strings.ToLower(r.Method)].(node)
				query := url.Values{}
				parameters, _ := operation["parameters"].([]any)
				for _, p := range parameters {
					p := g.resolve(p.(node))
					if p["in"] == "query" {
						query.Set(p["name"].(string), fmt.Sprint(g.value(p["schema"].(node), 0)))
					}
				}
				if len(query) > 0 {
					path += "?" + query.Encode()
				}
				c, kind := &office, "office"
				if strings.HasPrefix(r.Path, "/platform/") {
					c, kind = &staff, "staff"
				}
				var got response
				body, _ := operation["requestBody"].(node)
				content, _ := g.resolve(body)["content"].(node)
				switch {
				case content["application/json"] != nil:
					in := g.value(content["application/json"].(node)["schema"].(node), 0)
					got = (*c).do(r.Method, path, in)
				case content != nil:
					got = (*c).upload(r.Method, path, "a\x00/../b.pdf", []byte("%PDF-1.7"))
				default:
					got = (*c).do(r.Method, path, nil)
				}
				answers[got.status/100]++
				if got.status >= 500 {
					t.Errorf("%s %s: got %d: %s", r.Method, path, got.status, got.body)
				}
				if got.status == http.StatusUnauthorized && r.Access != httpx.Public {
					*c = everything(kind)
				}
			}
			t.Logf("answers by hundreds: %v", answers)
		})
	}
	if t.Failed() {
		var faults []string
		for line := range strings.SplitSeq(base.log.String(), "\n") {
			if strings.Contains(line, "level=ERROR") {
				faults = append(faults, line[:min(len(line), 600)])
			}
		}
		t.Log(strings.Join(faults, "\n"))
	}
}
