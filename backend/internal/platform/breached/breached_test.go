package breached

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestLeaked(t *testing.T) {
	// SHA-1 of "password" is 5BAA61E4C9B93F3F0682250B6CF8331B7EE68FD8.
	answer, status, asked := "", 200, ""
	list := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Path
		if r.Header.Get("Add-Padding") != "true" {
			t.Error("asked without padding")
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	defer list.Close()
	var log strings.Builder
	c := New(list.URL+"/", slog.New(slog.NewTextHandler(&log, nil)))
	for _, tc := range []struct {
		name, answer string
		status       int
		want         bool
		counts       string
	}{
		{"found", "0018A45C4D1DEF81644B54AB7F969B88D65:3\r\n1E4C9B93F3F0682250B6CF8331B7EE68FD8:10434004\r\n", 200, true, "leaked"},
		{"padding", "1E4C9B93F3F0682250B6CF8331B7EE68FD8:0\r\n", 200, false, "clean"},
		{"other passwords", "0018A45C4D1DEF81644B54AB7F969B88D65:3\r\n", 200, false, "clean"},
		{"out of order", "", 503, false, "failed"},
		{"a page of a hotel network", "<html>", 200, false, "failed"},
	} {
		answer, status = tc.answer, tc.status
		before := testutil.ToFloat64(c.results.WithLabelValues(tc.counts))
		if got := c.Leaked(t.Context(), "password"); got != tc.want {
			t.Errorf("%s: got %v", tc.name, got)
		}
		if testutil.ToFloat64(c.results.WithLabelValues(tc.counts)) != before+1 {
			t.Errorf("%s was not counted as %s", tc.name, tc.counts)
		}
	}
	if asked != "/range/5BAA6" {
		t.Errorf("told the list %q", asked)
	}
	list.Close()
	if c.Leaked(t.Context(), "password") {
		t.Error("found without a list")
	}
	if strings.Contains(strings.ToUpper(log.String()), "5BAA6") {
		t.Errorf("the log holds a part of the hash: %s", log.String())
	}
	if New("", nil).Leaked(t.Context(), "password") {
		t.Error("found although it is turned off")
	}
}
