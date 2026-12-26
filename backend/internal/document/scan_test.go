package document

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"testing"
)

// clamd answers one request like the real one, and returns what it was sent.
func clamd(t *testing.T, answer string) (addr string, got chan []byte) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	got = make(chan []byte, 1)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		command := make([]byte, len("zINSTREAM\x00"))
		_, _ = io.ReadFull(conn, command)
		body := []byte{}
		for string(command) == "zINSTREAM\x00" {
			var size uint32
			if binary.Read(conn, binary.BigEndian, &size) != nil || size == 0 {
				break
			}
			piece := make([]byte, size)
			_, _ = io.ReadFull(conn, piece)
			body = append(body, piece...)
		}
		got <- body
		_, _ = conn.Write([]byte(answer))
	}()
	return l.Addr().String(), got
}

func TestClamAV(t *testing.T) {
	t.Parallel()
	file := bytes.Repeat([]byte("%PDF-1.7 "), 20_000) // More than one piece.
	for answer, want := range map[string]struct {
		found string
		fails bool
	}{
		"stream: OK\x00":                          {},
		"stream: Eicar-Test-Signature FOUND\x00":  {found: "Eicar-Test-Signature"},
		"INSTREAM size limit exceeded. ERROR\x00": {fails: true},
		"":             {fails: true},
		"stream: OK":   {fails: true}, // Cut off, so it says nothing.
		"stream: \x00": {fails: true},
	} {
		addr, got := clamd(t, answer)
		found, err := ClamAV{Addr: addr}.Scan(t.Context(), bytes.NewReader(file))
		if found != want.found || (err != nil) != want.fails {
			t.Errorf("%q: found %q, %v", answer, found, err)
		}
		if !bytes.Equal(<-got, file) {
			t.Errorf("%q: the scanner got another file", answer)
		}
	}
	if _, err := (ClamAV{Addr: "127.0.0.1:1"}).Scan(t.Context(), strings.NewReader("x")); err == nil {
		t.Error("a scanner that is away finds everything clean")
	}
	addr, _ := clamd(t, "stream: OK\x00")
	if _, err := (ClamAV{Addr: addr}).Scan(t.Context(), brokenFile{}); err == nil {
		t.Error("a file that cannot be read is clean")
	}
}

type brokenFile struct{}

func (brokenFile) Read([]byte) (int, error) { return 0, errors.New("storage is away") }

// TestRealClamAV runs only where TEST_CLAMAV_ADDR names one: `make services-scanner`.
func TestRealClamAV(t *testing.T) {
	t.Parallel()
	addr := os.Getenv("TEST_CLAMAV_ADDR")
	if addr == "" {
		t.Skip("TEST_CLAMAV_ADDR is not set")
	}
	// Split, so that a scanner on a developer's computer does not take this file away.
	virus := `X5O!P%@AP[4\PZX54(P^)7CC)7}$` + testVirus + `!$H+H*`
	for body, want := range map[string]bool{"%PDF-1.7 fine": false, virus: true} {
		found, err := ClamAV{Addr: addr}.Scan(context.Background(), strings.NewReader(body))
		if err != nil || (found != "") != want {
			t.Errorf("found %q, %v", found, err)
		}
	}
}
