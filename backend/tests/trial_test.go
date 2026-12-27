package tests

import (
	"testing"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/devseed"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/identity"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
)

// TestTrial fills an installation on the internet with invented people, whose passwords nobody can guess.
func TestTrial(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	files, err := document.NewS3(document.S3Config(storage))
	must(t, err)
	box, err := secure.NewBox(make([]byte, 32))
	must(t, err)
	members := authorization.NewService(e.db, identity.NewService(e.db, hasher, box, storageURL))
	trial := func() map[string]string {
		t.Helper()
		logins, err := devseed.Trial(t.Context(), e.db, members, hasher, files)
		must(t, err)
		out, passwords := map[string]string{}, map[string]bool{}
		for _, l := range logins {
			out[l.Email], passwords[l.Password] = l.Password, true
		}
		if len(logins) < 50 || len(passwords) != len(logins) {
			t.Fatalf("%d people have %d passwords", len(logins), len(passwords))
		}
		return out
	}
	first := trial()
	second := trial()
	if len(first) != len(second) {
		t.Errorf("the second time there were %d people instead of %d", len(second), len(first))
	}
	login := func(password string) int {
		return e.client().do("POST", "/auth/login", map[string]string{"email": "treasurer@example.com", "password": password}).status
	}
	if login(devseed.Password) != 401 || login(first["treasurer@example.com"]) != 401 {
		t.Error("an old or a public password works")
	}
	if got := login(second["treasurer@example.com"]); got != 200 {
		t.Errorf("the new password: %d", got)
	}

	other := newEnv(t)
	other.tenant("real")
	if _, err := devseed.Trial(t.Context(), other.db, members, hasher, files); err == nil {
		t.Error("it went into an installation with other accounts")
	}
}
