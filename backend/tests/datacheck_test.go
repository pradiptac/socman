package tests

import (
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/datacheck"
	"github.com/pradiptac/socman/backend/internal/devseed"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/identity"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
)

// TestDataCheck damages the development data in the ways that a bad restore would.
func TestDataCheck(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	files, err := document.NewS3(document.S3Config(storage))
	must(t, err)
	box, err := secure.NewBox(make([]byte, 32))
	must(t, err)
	must(t, devseed.Run(ctx, e.db, authorization.NewService(e.db, identity.NewService(e.db, hasher, box, storageURL)), hasher, files, devseed.Password))
	check := func() []string {
		t.Helper()
		r, err := datacheck.Check(ctx, e.db, files)
		must(t, err)
		if r.Files == 0 || r.Newest.IsZero() {
			t.Error("it looked at nothing")
		}
		slices.Sort(r.Problems)
		return r.Problems
	}
	if got := check(); len(got) > 0 {
		t.Fatalf("good data has problems: %v", got)
	}

	// The rules of the tables would refuse all of this.
	damage := func(sql string) {
		t.Helper()
		must(t, e.owner.AcquireFunc(ctx, func(c *pgxpool.Conn) error {
			return pgx.BeginFunc(ctx, c, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "SET LOCAL session_replication_role = replica; "+sql)
				return err
			})
		}))
	}
	damage(`DELETE FROM finance.journal_lines WHERE id = (SELECT id FROM finance.ledger WHERE debit_minor > 0 ORDER BY posted_on, id LIMIT 1);
		DELETE FROM finance.allocations WHERE id = (SELECT id FROM finance.allocations ORDER BY id LIMIT 1);
		DELETE FROM finance.payments WHERE id = (SELECT id FROM finance.payments ORDER BY number LIMIT 1);
		UPDATE documents.files SET size_bytes = size_bytes + 1 WHERE id = (SELECT id FROM documents.files ORDER BY id LIMIT 1);
		UPDATE documents.files SET storage_key = 'gone' WHERE id = (SELECT id FROM documents.files ORDER BY id DESC LIMIT 1)`)
	got := strings.Join(check(), "\n")
	for _, want := range []string{
		"Ledger entries whose two sides differ: 1", "Bills that count more", "gap in the numbers", "another size than recorded: 1", "missing in the storage: 1",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("nothing about %q in:\n%s", want, got)
		}
	}
}
