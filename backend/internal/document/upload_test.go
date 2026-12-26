package document

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCleanName(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"deed.pdf":                 "deed.pdf",
		`C:\scans\deed.exe`:        "deed.pdf",
		"../../etc/passwd":         "passwd.pdf",
		"बिक्री विलेख.pdf":         "बिक्री विलेख.pdf",
		"a\r\nSet-Cookie: x=1.pdf": "aSet-Cookie x1.pdf",
		".pdf":                     "file.pdf",
		"":                         "file.pdf",
		strings.Repeat("é", 300):   strings.Repeat("é", 196) + ".pdf",
	} {
		if got := cleanName(name, ".pdf"); got != want {
			t.Errorf("%q became %q, want %q", name, got, want)
		}
	}
}

func TestOnlyAFewUploadsAtOnce(t *testing.T) {
	u := uploads{of: map[uuid.UUID]int{}}
	ctx, end := context.WithCancel(context.Background())
	for range ownUploads {
		if err := u.enter(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if u.enter(ctx) == nil {
		t.Error("one more got in")
	}
	end()
	for range 1000 {
		if u.enter(t.Context()) == nil {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Error("there is no room after the first ones ended")
}
