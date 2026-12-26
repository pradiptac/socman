// Package breached asks a public list whether a password was ever stolen, without telling it the password.
package breached

import (
	"bufio"
	"context"
	"crypto/sha1" //nolint:gosec // The list is sorted by it. Nothing is protected with it.
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Checker uses the range search of Have I Been Pwned, or of a copy that speaks the same way. Only the first five
// characters of a hash leave us, which hundreds of passwords share.
type Checker struct {
	address string
	client  *http.Client
	log     *slog.Logger
	results *prometheus.CounterVec
}

// New returns a checker. Without an address it finds nothing.
func New(address string, log *slog.Logger) *Checker {
	return &Checker{
		strings.TrimRight(address, "/"), &http.Client{Timeout: 3 * time.Second}, log,
		prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "password_leak_checks_total", Help: "New passwords looked up in the list of stolen ones, by result.",
		}, []string{"result"}),
	}
}

func (c *Checker) Collector() prometheus.Collector { return c.results }

// Leaked says whether the list has this password. If the list does not answer, nobody is kept from their account:
// the answer is no, and the metric tells us.
func (c *Checker) Leaked(ctx context.Context, password string) bool {
	if c == nil || c.address == "" {
		return false
	}
	found, err := c.look(ctx, password)
	switch {
	case err != nil:
		c.results.WithLabelValues("failed").Inc()
		c.log.WarnContext(ctx, "a new password was not checked against the list of stolen ones", "error", err)
	case found:
		c.results.WithLabelValues("leaked").Inc()
	default:
		c.results.WithLabelValues("clean").Inc()
	}
	return found
}

func (c *Checker) look(ctx context.Context, password string) (bool, error) {
	sum := sha1.Sum([]byte(password)) //nolint:gosec // See above.
	hash := strings.ToUpper(hex.EncodeToString(sum[:]))
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, c.address+"/range/"+hash[:5], nil)
	if err != nil {
		return false, errors.New("the address of the list is wrong")
	}
	r.Header.Set("Add-Padding", "true") // Hides from onlookers how long the answer is.
	r.Header.Set("User-Agent", "password-check")
	res, err := c.client.Do(r)
	if err != nil {
		// Its text would hold the address, and with it the start of the hash.
		return false, fmt.Errorf("the list did not answer: %w", errors.Unwrap(err))
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return false, fmt.Errorf("the list answered with status %d", res.StatusCode)
	}
	found := false
	lines := bufio.NewScanner(io.LimitReader(res.Body, 1<<20))
	for lines.Scan() {
		rest, count, ok := strings.Cut(strings.TrimSpace(lines.Text()), ":")
		if !ok {
			return false, errors.New("the list answered something else")
		}
		// Padding has a count of 0.
		found = found || strings.EqualFold(rest, hash[5:]) && count != "0"
	}
	return found, lines.Err()
}
