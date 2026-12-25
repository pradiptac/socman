package logging

import (
	"bytes"
	"strings"
	"testing"

	"github.com/pradiptac/socman/backend/internal/platform/reqctx"
)

func TestRedaction(t *testing.T) {
	var out bytes.Buffer
	ctx := reqctx.With(t.Context(), reqctx.Info{RequestID: "req_1"})
	New(&out, "info").InfoContext(ctx, "sign in", "password", "hunter2", "refresh_token", "abc123",
		"user_email", "a@example.com", "route", "/auth/login")
	line := out.String()
	for _, leaked := range []string{"hunter2", "abc123", "a@example.com"} {
		if strings.Contains(line, leaked) {
			t.Errorf("%q reached the log: %s", leaked, line)
		}
	}
	for _, want := range []string{"/auth/login", "req_1"} {
		if !strings.Contains(line, want) {
			t.Errorf("%q is missing: %s", want, line)
		}
	}
}
