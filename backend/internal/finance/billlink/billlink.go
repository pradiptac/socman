// Package billlink finds whose bills a link shows. Somebody who owns a shop has no login, and their link does not say which
// customer it belongs to, so this is the one place of the accounts that looks across customers. See ADR-0082.
package billlink

import (
	"context"
	"net/http"
	"time"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/reqctx"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
)

const (
	window = 15 * time.Minute
	// perNetwork is enough to read and print many bills, and far too little to guess a link.
	perNetwork = 120
)

type Service struct{ db *database.DB }

func New(db *database.DB) Service { return Service{db} }

// Find returns the payer of a link that still works. The answer does not say why one no longer does.
func (s Service) Find(ctx context.Context, token string) (r dbgen.FindPayerLinkRow, err error) {
	tooMany := false
	if err := s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		// Counted before it is judged.
		row, err := q.CountAuthAttempt(ctx, dbgen.CountAuthAttemptParams{Key: "bill-link:" + reqctx.From(ctx).Network(), TimeWindow: window})
		tooMany = row.Attempts > perNetwork
		return err
	}); err != nil {
		return r, err
	}
	if tooMany {
		return r, apperr.TooManyAttempts()
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		r, err = q.FindPayerLink(ctx, secure.HashToken(token))
		return err
	})
	if database.IsNoRows(err) {
		return r, apperr.New(http.StatusNotFound, "LINK_UNKNOWN", "This link no longer works. Ask the office of the society for a new one.")
	}
	return r, err
}
