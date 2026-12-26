package tests

import (
	"bytes"
	"compress/gzip"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/pradiptac/socman/backend/internal/auditcopy"
	"github.com/pradiptac/socman/backend/internal/platform/config"
)

// TestAuditCopies does what somebody would try who has taken over the database, and the key of the storage too.
func TestAuditCopies(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	store, err := minio.New(storageURL.Host, &minio.Options{Creds: credentials.NewStaticV4(storage.AccessKey, storage.SecretKey, ""), Region: storage.Region, BucketLookup: minio.BucketLookupPath})
	must(t, err)
	bucket := "audit-" + uuid.NewString()
	must(t, store.MakeBucket(ctx, bucket, minio.MakeBucketOptions{ObjectLocking: true}))
	at := time.Date(2026, 3, 4, 0, 30, 0, 0, time.UTC)
	copier := func(bucket string) *auditcopy.Copier {
		c, err := auditcopy.New(e.db, config.AuditStorage{
			Endpoint: storageURL, Region: storage.Region, Bucket: bucket, AccessKey: storage.AccessKey, SecretKey: storage.SecretKey, KeepDays: int(time.Since(at).Hours()/24) + 2,
		}, slog.New(slog.DiscardHandler))
		must(t, err)
		return c.At(func() time.Time { return at })
	}
	c := copier(bucket)
	check := func() string {
		t.Helper()
		r, err := c.Check(ctx)
		must(t, err)
		return strings.Join(r.Problems, "\n")
	}
	copies := func() int { return scalar[int](e, `SELECT count(*) FROM audit.copies`) }
	must(t, c.Run(ctx))
	if copies() != 0 {
		t.Error("copied nothing")
	}

	tenant := e.tenant("acme")
	add := func(when, action string) uuid.UUID {
		return scalar[uuid.UUID](e, `INSERT INTO audit.audit_events (tenant_id, action, resource_type, outcome, occurred_at, metadata) VALUES ($1, $2, 'r', 'success', $3::text::timestamptz, '{"n": 1.50}') RETURNING id`, tenant, action, when)
	}
	first := add("2026-03-01T10:00:00.123456+05:30", "a")
	add("2026-03-03T23:59:59Z", "last moment")
	e.exec(`INSERT INTO audit.security_events (event_type, outcome, occurred_at, ip_address) VALUES ('login', 'success', '2026-03-01T00:00:00Z', '10.0.0.1')`)

	must(t, c.Run(ctx)) // The day before yesterday is over. Yesterday may still have work under way.
	if got := copies(); got != 2 {
		t.Errorf("%d copies half an hour after midnight", got)
	}
	at = at.Add(time.Hour)
	must(t, c.Run(ctx))
	must(t, c.Run(ctx))
	if got := scalar[string](e, `SELECT string_agg(events::text, ',' ORDER BY day) FROM audit.copies`); got != "2,0,1" {
		t.Errorf("the days have %s events", got)
	}
	if got := check(); got != "" {
		t.Errorf("found %s", got)
	}
	o, err := store.GetObject(ctx, bucket, "audit/2026/2026-03-01.jsonl.gz", minio.GetObjectOptions{})
	must(t, err)
	zip, err := gzip.NewReader(o)
	must(t, err)
	text, err := io.ReadAll(zip)
	must(t, err)
	if s := string(text); strings.Count(s, "\n") != 3 || !strings.Contains(s, `"occurred_at": "2026-03-01T04:30:00.123456"`) || !strings.Contains(s, `"trail": "security"`) {
		t.Errorf("the copy holds %s", s)
	}

	// The copies cannot be deleted, not even by whoever has the key.
	for v := range store.ListObjects(ctx, bucket, minio.ListObjectsOptions{Prefix: "audit/", Recursive: true, WithVersions: true}) {
		must(t, v.Err)
		if err := store.RemoveObject(ctx, bucket, v.Key, minio.RemoveObjectOptions{VersionID: v.VersionID, GovernanceBypass: true}); err == nil {
			t.Errorf("deleted %s", v.Key)
		}
	}

	// Someone tells the copier that it has copied the future. It goes on, and a check sees when it does not.
	at = at.Add(24 * time.Hour)
	if got := check(); got != "" {
		t.Errorf("found %s one day later", got)
	}
	e.exec(`INSERT INTO audit.copies (day, object_key, events, sha256, locked_until) VALUES ('2099-01-01', 'audit/x', 0, decode(repeat('00', 32), 'hex'), '2020-01-01')`)
	at = at.Add(24 * time.Hour)
	if got := check(); !strings.Contains(got, "nothing has been copied since 2026-03-03") {
		t.Errorf("found %q", got)
	}
	e.exec(`ALTER TABLE audit.copies DISABLE TRIGGER USER; DELETE FROM audit.copies WHERE day = '2099-01-01'`)
	at = at.Add(-48 * time.Hour)

	// Someone with every right over the database rewrites history.
	e.exec(`ALTER TABLE audit.audit_events DISABLE TRIGGER USER; UPDATE audit.audit_events SET action = 'harmless' WHERE id = '` + first.String() + `'`)
	if got := check(); got != "2026-03-01: event "+first.String()+" has another action in the database" {
		t.Errorf("found %s", got)
	}
	e.exec(`UPDATE audit.audit_events SET action = 'a' WHERE id = $1`, first)
	e.exec(`DELETE FROM audit.audit_events WHERE action = 'last moment'`)
	later := add("2026-03-02T10:00:00Z", "invented")
	got := check()
	for _, want := range []string{"is no longer in the database", "2026-03-02: event " + later.String() + " came into the database after the copy"} {
		if !strings.Contains(got, want) {
			t.Errorf("found %s, not %q", got, want)
		}
	}
	// And writes over a copy, or hides it.
	_, err = store.PutObject(ctx, bucket, "audit/2026/2026-03-02.jsonl.gz", bytes.NewReader([]byte("x")), 1, minio.PutObjectOptions{})
	must(t, err)
	must(t, store.RemoveObject(ctx, bucket, "audit/2026/2026-03-01.jsonl.gz", minio.RemoveObjectOptions{}))
	got = check()
	for _, want := range []string{"2026-03-02.jsonl.gz: somebody wrote something else over it", "2026-03-01.jsonl.gz: somebody tried to delete it", "2026-03-02: event " + later.String()} {
		if !strings.Contains(got, want) {
			t.Errorf("found %s, not %q", got, want)
		}
	}

	// A bucket without locks is refused, and nothing is written down as copied.
	open := "open-" + uuid.NewString()
	must(t, store.MakeBucket(ctx, open, minio.MakeBucketOptions{}))
	at = at.Add(24 * time.Hour)
	if err := copier(open).Run(ctx); err == nil || copies() != 3 {
		t.Errorf("copied to a bucket without locks: %v, %d copies", err, copies())
	}
}
