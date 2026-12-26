package httpx

import (
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestTextWithNUL(t *testing.T) {
	t.Parallel()
	for body, want := range map[string]bool{`{"a": "x\u0000"}`: true, `{"a": "\\u0000"}`: false, `{"a": "\\\u0000"}`: true, `{"a": "\u0001 u0000"}`: false, `\`: false} {
		if got := holdsNUL([]byte(body)); got != want {
			t.Errorf("%s: %v", body, got)
		}
	}
}

func TestClientIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	for _, tc := range []struct{ name, remote, forwarded, want string }{
		{"direct client", "203.0.113.9:1", "", "203.0.113.9"},
		{"direct client cannot forge", "203.0.113.9:1", "1.1.1.1", "203.0.113.9"},
		{"through our proxy", "10.0.0.1:1", "203.0.113.9", "203.0.113.9"},
		{"forged entry before the real one", "10.0.0.1:1", "1.1.1.1, 203.0.113.9", "203.0.113.9"},
		{"two of our proxies", "10.0.0.1:1", "203.0.113.9, 10.0.0.2", "203.0.113.9"},
		{"garbage", "10.0.0.1:1", "nonsense", "10.0.0.1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = tc.remote
			if tc.forwarded != "" {
				r.Header.Set("X-Forwarded-For", tc.forwarded)
			}
			if got := clientIP(r, trusted).String(); got != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestCursorRoundTrip(t *testing.T) {
	at, id := time.Date(2026, 1, 2, 3, 4, 5, 678901000, time.UTC), uuid.New()
	page := NewPage([]int{1, 2}, Cursor{Limit: 1},
		func(int) (time.Time, uuid.UUID) { return at, id }, func(n int) int { return n })
	if len(page.Items) != 1 || page.NextCursor == "" {
		t.Fatalf("unexpected page: %+v", page)
	}
	c, err := ParseCursor(httptest.NewRequest("GET", "/?limit=7&cursor="+page.NextCursor, nil))
	if err != nil || !c.BeforeAt.Equal(at) || c.BeforeID != id || c.Limit != 7 {
		t.Fatalf("got %+v, %v", c, err)
	}
	for _, bad := range []string{"?limit=0", "?limit=201", "?limit=x", "?cursor=!!", "?cursor=YWJj"} {
		if _, err := ParseCursor(httptest.NewRequest("GET", "/"+bad, nil)); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
}
