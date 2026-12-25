package document

import (
	"strings"
	"testing"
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
