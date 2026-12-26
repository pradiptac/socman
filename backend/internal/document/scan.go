package document

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
)

// What is known about a file. The database queues the check when a file is added.
const (
	scanWaiting   = "waiting"
	scanClean     = "clean"
	scanInfected  = "infected"
	scanNotNeeded = "not_needed"

	eventScan = "document.scan"
)

// Scanner looks for viruses. It returns the name of what it found, or nothing. An error means that it could
// not tell, and the file stays closed.
type Scanner interface {
	Scan(ctx context.Context, file io.Reader) (found string, err error)
}

// ClamAV asks a clamd, which must be reachable from our own network only.
type ClamAV struct{ Addr string }

const scanTimeout = 45 * time.Second

// Ping says whether the scanner is there.
func (c ClamAV) Ping(ctx context.Context) error {
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", c.Addr)
	if err != nil {
		return fmt.Errorf("virus scanner: %w", err)
	}
	defer func() { _ = conn.Close() }()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	if _, err := conn.Write([]byte("zPING\x00")); err != nil {
		return fmt.Errorf("virus scanner: %w", err)
	}
	answer, err := bufio.NewReader(io.LimitReader(conn, 64)).ReadString(0)
	if err != nil || strings.Trim(answer, "\x00") != "PONG" {
		return fmt.Errorf("virus scanner: answered %q: %w", answer, err)
	}
	return nil
}

// Scan speaks the INSTREAM command: pieces with their length in front, and an empty one at the end.
func (c ClamAV) Scan(ctx context.Context, file io.Reader) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, scanTimeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", c.Addr)
	if err != nil {
		return "", fmt.Errorf("virus scanner: %w", err)
	}
	defer func() { _ = conn.Close() }()
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)

	if _, err := conn.Write([]byte("zINSTREAM\x00")); err != nil {
		return "", fmt.Errorf("virus scanner: %w", err)
	}
	piece := make([]byte, 4+64<<10)
	for {
		n, err := file.Read(piece[4:])
		if n > 0 {
			binary.BigEndian.PutUint32(piece, uint32(n)) //nolint:gosec // At most the size of a piece.
			if _, err := conn.Write(piece[:4+n]); err != nil {
				return "", fmt.Errorf("virus scanner: %w", err)
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("read file: %w", err)
		}
	}
	if _, err := conn.Write(make([]byte, 4)); err != nil {
		return "", fmt.Errorf("virus scanner: %w", err)
	}
	answer, err := bufio.NewReader(io.LimitReader(conn, 4096)).ReadString(0)
	if err != nil {
		return "", fmt.Errorf("virus scanner: %w", err)
	}
	answer = strings.TrimPrefix(strings.Trim(answer, "\x00\n"), "stream: ")
	if answer == "OK" {
		return "", nil
	}
	if name, ok := strings.CutSuffix(answer, " FOUND"); ok {
		return name, nil
	}
	return "", fmt.Errorf("virus scanner: %s", answer)
}

// SimulatedScanner finds only the harmless text by which scanners are tested. It is for development.
type SimulatedScanner struct{}

const testVirus = `EICAR-STANDARD-ANTIVIRUS-TEST-FILE`

func (SimulatedScanner) Scan(_ context.Context, file io.Reader) (string, error) {
	body, err := io.ReadAll(file)
	if err != nil || !bytes.Contains(body, []byte(testVirus)) {
		return "", err
	}
	return "Eicar-Test-Signature", nil
}

// Handlers returns the background jobs of this package.
func Handlers(store Store, scanner Scanner) map[string]outbox.Handler {
	return map[string]outbox.Handler{eventScan: {Run: func(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
		return check(ctx, q, store, scanner, e)
	}}}
}

func check(ctx context.Context, q *dbgen.Queries, store Store, scanner Scanner, e dbgen.IntegrationsOutboxEvent) error {
	f, err := q.GetFile(ctx, e.AggregateID)
	if err != nil || f.Scan != scanWaiting {
		return err
	}
	body, err := store.Get(ctx, f.StorageKey)
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	found, err := scanner.Scan(ctx, body)
	if err != nil {
		return err
	}
	if found == "" {
		_, err := q.SetFileScan(ctx, dbgen.SetFileScanParams{Scan: scanClean, ID: f.ID})
		return err
	}
	if _, err := q.SetFileScan(ctx, dbgen.SetFileScanParams{Scan: scanInfected, ID: f.ID}); err != nil {
		return err
	}
	if err := audit.Record(ctx, q, audit.Event{
		TenantID: &f.TenantID, SocietyID: &f.SocietyID, Action: "documents.file.infected", ResourceType: "file", ResourceID: &f.ID,
		Outcome: audit.Success, Metadata: map[string]any{"found": found, "user_id": f.UploadedBy},
	}); err != nil {
		return err
	}
	return notification.Announce(ctx, q, f.TenantID, notification.Announcement{
		SocietyID: f.SocietyID, Topic: notification.Requests, Title: "A file that you added holds a virus, so nobody can open it: " + f.FileName,
		Path: "/messages", SubjectType: "file", SubjectID: f.ID, UserID: &f.UploadedBy,
	})
}
