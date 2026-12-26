// Package auditcopy keeps a second audit trail outside the database, in storage that refuses to change or delete
// anything until a date has passed. Whoever takes over the database cannot hide what they did before the last copy.
// See ADR-0034.
package auditcopy

import (
	"bufio"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/config"
	"github.com/pradiptac/socman/backend/internal/platform/database"
)

const (
	folder = "audit/"
	// settle is how long after midnight a day is copied, so that slow work of that day is in it.
	settle = time.Hour
	day    = 24 * time.Hour
)

// Copier writes the copies and checks them. Without a storage it does nothing.
type Copier struct {
	db     *database.DB
	store  *minio.Client
	bucket string
	keep   time.Duration
	log    *slog.Logger
	now    func() time.Time
}

func New(db *database.DB, c config.AuditStorage, log *slog.Logger) (*Copier, error) {
	out := &Copier{db: db, bucket: c.Bucket, keep: time.Duration(c.KeepDays) * day, log: log, now: time.Now}
	if !c.On() {
		return out, nil
	}
	var err error
	if out.store, err = minio.New(c.Endpoint.Host, &minio.Options{
		Creds:  credentials.NewStaticV4(c.AccessKey, c.SecretKey, ""),
		Secure: c.Endpoint.Scheme == "https", Region: c.Region, BucketLookup: minio.BucketLookupPath,
	}); err != nil {
		return nil, fmt.Errorf("storage for the audit trail: %w", err)
	}
	return out, nil
}

// At makes the copier believe in another time. For tests.
func (c *Copier) At(now func() time.Time) *Copier { c.now = now; return c }

func (c *Copier) On() bool { return c.store != nil }

func (c *Copier) today() pgtype.Date {
	return pgtype.Date{Time: c.now().UTC().Truncate(day), Valid: true}
}

func keyOf(d time.Time) string { return folder + d.Format("2006/2006-01-02") + ".jsonl.gz" }

// header is the first line of each copy. It names the copy before, so that none can be taken out unseen.
type header struct {
	Day      string `json:"day"`
	Previous string `json:"previous"`
}

// Run copies every day that is over and has no copy yet, the oldest first.
func (c *Copier) Run(ctx context.Context) error {
	if !c.On() {
		return nil
	}
	for {
		more, err := c.next(ctx)
		if err != nil || !more {
			return err
		}
	}
}

func (c *Copier) next(ctx context.Context) (more bool, err error) {
	err = c.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		if mine, err := q.LockAuditCopies(ctx); err != nil || !mine {
			return err
		}
		var from time.Time
		last, err := q.LastAuditCopy(ctx, c.today())
		switch {
		case err == nil:
			from = last.Day.Time.Add(day)
		case database.IsNoRows(err):
			first, err := q.FirstAuditDay(ctx)
			if err != nil || !first.Valid {
				return err
			}
			from = first.Time.Truncate(day)
		default:
			return err
		}
		if c.now().Before(from.Add(day + settle)) {
			return nil
		}
		body, events, err := build(ctx, q, from, last.Sha256)
		if err != nil {
			return err
		}
		until, err := c.put(ctx, keyOf(from), body)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(body)
		more = true
		return q.AddAuditCopy(ctx, dbgen.AddAuditCopyParams{
			Day: pgtype.Date{Time: from, Valid: true}, ObjectKey: keyOf(from), Events: events, Sha256: sum[:], LockedUntil: until,
		})
	})
	return more, err
}

// build writes one day. The same events always make the same bytes, so it does no harm to write a day twice.
func build(ctx context.Context, q *dbgen.Queries, from time.Time, previous []byte) ([]byte, int32, error) {
	var out bytes.Buffer
	zip := gzip.NewWriter(&out)
	first, err := json.Marshal(header{from.Format(time.DateOnly), hex.EncodeToString(previous)})
	if err != nil {
		return nil, 0, err
	}
	if _, err := zip.Write(append(first, '\n')); err != nil {
		return nil, 0, err
	}
	var events int32
	if err := eachLine(ctx, q, from, func(line string) error {
		events++
		_, err := io.WriteString(zip, line+"\n")
		return err
	}); err != nil {
		return nil, 0, err
	}
	if err := zip.Close(); err != nil {
		return nil, 0, err
	}
	return out.Bytes(), events, nil
}

// eachLine reads a day hour by hour, because a busy one is large.
func eachLine(ctx context.Context, q *dbgen.Queries, from time.Time, do func(string) error) error {
	for hour := from; hour.Before(from.Add(day)); hour = hour.Add(time.Hour) {
		lines, err := q.ListAuditLines(ctx, dbgen.ListAuditLinesParams{FromAt: hour, UntilAt: hour.Add(time.Hour)})
		if err != nil {
			return err
		}
		for _, line := range lines {
			if err := do(line); err != nil {
				return err
			}
		}
	}
	return nil
}

// put stores a copy and makes sure that the storage really locked it.
func (c *Copier) put(ctx context.Context, key string, body []byte) (time.Time, error) {
	until := c.now().Add(c.keep).UTC().Truncate(time.Second)
	stored, err := c.store.PutObject(ctx, c.bucket, key, bytes.NewReader(body), int64(len(body)), minio.PutObjectOptions{
		ContentType: "application/gzip", Mode: minio.Compliance, RetainUntilDate: until, SendContentMd5: true,
	})
	if err != nil {
		return until, fmt.Errorf("store the copy of the audit trail: %w", err)
	}
	mode, locked, err := c.store.GetObjectRetention(ctx, c.bucket, key, stored.VersionID)
	if err != nil {
		return until, fmt.Errorf("ask whether the copy of the audit trail is locked: %w", err)
	}
	if stored.VersionID == "" || mode == nil || *mode != minio.Compliance || locked == nil || locked.Before(until) {
		return until, errors.New("the storage took the copy of the audit trail but did not lock it; its bucket needs object lock")
	}
	return until, nil
}

// Report is what a check found.
type Report struct {
	Days     int      `json:"days"`
	Events   int      `json:"events"`
	Until    string   `json:"until"`
	Problems []string `json:"problems"`
}

// Check reads every copy from the storage itself and compares it with the database. It trusts neither: the copies
// have to form an unbroken chain, and each event has to be the same in both.
func (c *Copier) Check(ctx context.Context) (r Report, err error) {
	if !c.On() {
		return r, errors.New("no storage for copies of the audit trail is set")
	}
	problem := func(format string, args ...any) { r.Problems = append(r.Problems, fmt.Sprintf(format, args...)) }
	kept := map[string][]minio.ObjectInfo{}
	for o := range c.store.ListObjects(ctx, c.bucket, minio.ListObjectsOptions{Prefix: folder, Recursive: true, WithVersions: true}) {
		if o.Err != nil {
			return r, fmt.Errorf("list the copies: %w", o.Err)
		}
		if o.IsDeleteMarker {
			problem("%s: somebody tried to delete it", o.Key)
			continue
		}
		kept[o.Key] = append(kept[o.Key], o)
	}
	keys := make([]string, 0, len(kept))
	for key := range kept {
		keys = append(keys, key)
	}
	slices.Sort(keys)

	recorded := map[string]dbgen.AuditCopy{}
	if err := c.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		rows, err := q.ListAuditCopies(ctx, pgtype.Date{Time: time.Time{}, Valid: true})
		for _, row := range rows {
			recorded[row.ObjectKey] = row
			// The database may lie about the date until which it was locked.
			if _, ok := kept[row.ObjectKey]; !ok && (row.LockedUntil.After(c.now()) || row.Day.Time.After(c.now().Add(day-c.keep))) {
				problem("%s: the copy is gone", row.ObjectKey)
			}
		}
		return err
	}); err != nil {
		return r, err
	}

	var expected time.Time
	previous := ""
	for i, key := range keys {
		// The oldest version is the true one. Whatever was written over it came later.
		versions := kept[key]
		slices.Reverse(versions) // The storage names the newest first, and gives times in seconds.
		slices.SortStableFunc(versions, func(a, b minio.ObjectInfo) int { return a.LastModified.Compare(b.LastModified) })
		for _, later := range versions[1:] {
			if later.ETag != versions[0].ETag {
				problem("%s: somebody wrote something else over it", key)
			}
		}
		body, err := c.read(ctx, key, versions[0].VersionID)
		if err != nil {
			return r, err
		}
		sum := sha256.Sum256(body)
		if row, ok := recorded[key]; ok && !bytes.Equal(row.Sha256, sum[:]) {
			problem("%s: the database remembers a different copy", key)
		}
		head, lines, err := open(body)
		if err != nil {
			problem("%s: cannot be read: %v", key, err)
			continue
		}
		at, err := time.Parse(time.DateOnly, head.Day)
		if err != nil || keyOf(at) != key {
			problem("%s: says that it is the copy of %q", key, head.Day)
			continue
		}
		if i > 0 && !at.Equal(expected) {
			problem("%s: the copy before it, of %s, is missing", key, expected.Format(time.DateOnly))
		} else if i > 0 && head.Previous != previous {
			problem("%s: does not follow from the copy before it", key)
		}
		expected, previous = at.Add(day), hex.EncodeToString(sum[:])
		r.Days, r.Events, r.Until = r.Days+1, r.Events+len(lines), head.Day
		if err := c.compare(ctx, at, lines, func(format string, args ...any) { problem(head.Day+": "+format, args...) }); err != nil {
			return r, err
		}
	}
	// Copies that end early hide everything after them. Yesterday may still be on its way.
	if late := c.today().Time.Add(-day); expected.Before(late) {
		var first pgtype.Timestamp
		if err := c.db.SystemTx(ctx, func(q *dbgen.Queries) (err error) { first, err = q.FirstAuditDay(ctx); return err }); err != nil {
			return r, err
		}
		if len(keys) > 0 || first.Valid && first.Time.Before(late) {
			problem("nothing has been copied since %s", cmp.Or(r.Until, "the beginning"))
		}
	}
	return r, nil
}

func (c *Copier) read(ctx context.Context, key, version string) ([]byte, error) {
	o, err := c.store.GetObject(ctx, c.bucket, key, minio.GetObjectOptions{VersionID: version})
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", key, err)
	}
	defer func() { _ = o.Close() }()
	body, err := io.ReadAll(o)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", key, err)
	}
	return body, nil
}

func open(body []byte) (head header, lines []map[string]any, err error) {
	zip, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return head, nil, err
	}
	in := bufio.NewReader(zip)
	first, err := in.ReadString('\n')
	if err != nil {
		return head, nil, err
	}
	if err := json.Unmarshal([]byte(first), &head); err != nil {
		return head, nil, err
	}
	for dec := json.NewDecoder(in); ; {
		var line map[string]any
		if err := dec.Decode(&line); errors.Is(err, io.EOF) {
			return head, lines, nil
		} else if err != nil {
			return head, nil, err
		}
		lines = append(lines, line)
	}
}

// compare looks at the fields that the copy has. Later releases may add fields to the database.
func (c *Copier) compare(ctx context.Context, at time.Time, lines []map[string]any, problem func(string, ...any)) error {
	now := map[any]map[string]any{}
	if err := c.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		return eachLine(ctx, q, at, func(text string) error {
			var line map[string]any
			if err := json.NewDecoder(strings.NewReader(text)).Decode(&line); err != nil {
				return err
			}
			now[line["id"]] = line
			return nil
		})
	}); err != nil {
		return err
	}
	for _, line := range lines {
		id := line["id"]
		have, ok := now[id]
		if !ok {
			problem("event %v is no longer in the database", id)
			continue
		}
		delete(now, id)
		for field, value := range line {
			if !reflect.DeepEqual(have[field], value) {
				problem("event %v has another %s in the database", id, field)
			}
		}
	}
	for id := range now {
		problem("event %v came into the database after the copy", id)
	}
	return nil
}

var (
	onDesc    = prometheus.NewDesc("audit_copy_configured", "Whether the audit trail is copied to locked storage.", nil, nil)
	untilDesc = prometheus.NewDesc("audit_copied_until_timestamp_seconds", "The end of the last day of the audit trail that has a copy.", nil, nil)
)

func (c *Copier) Describe(ch chan<- *prometheus.Desc) { ch <- onDesc; ch <- untilDesc }

func (c *Copier) Collect(ch chan<- prometheus.Metric) {
	on := 0.0
	if c.On() {
		on = 1
	}
	ch <- prometheus.MustNewConstMetric(onDesc, prometheus.GaugeValue, on)
	if on == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := c.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		last, err := q.LastAuditCopy(ctx, c.today())
		if database.IsNoRows(err) {
			ch <- prometheus.MustNewConstMetric(untilDesc, prometheus.GaugeValue, 0)
			return nil
		}
		if err == nil {
			ch <- prometheus.MustNewConstMetric(untilDesc, prometheus.GaugeValue, float64(last.Day.Time.Add(day).Unix()))
		}
		return err
	}); err != nil {
		c.log.Error("the state of the audit copies is not known", "error", err)
	}
}
