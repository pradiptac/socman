// Package lettercheck finds a letter by the code that is printed on it. Whoever holds the paper, such as a bank, has no login and
// does not know which customer of ours it comes from, so this looks across customers. See ADR-0084.
package lettercheck

import (
	"context"
	"net/http"
	"time"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/reqctx"
)

const (
	window = 15 * time.Minute
	// perNetwork is enough for an office that checks a pile of letters, and far too little to guess a code.
	perNetwork = 60
)

type Service struct{ db *database.DB }

func New(db *database.DB) Service { return Service{db} }

func (s Service) Find(ctx context.Context, code string) (r dbgen.CheckLetterRow, err error) {
	tooMany := false
	if err := s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		// Counted before it is judged.
		row, err := q.CountAuthAttempt(ctx, dbgen.CountAuthAttemptParams{Key: "letter-check:" + reqctx.From(ctx).Network(), TimeWindow: window})
		tooMany = row.Attempts > perNetwork
		return err
	}); err != nil {
		return r, err
	}
	if tooMany {
		return r, apperr.TooManyAttempts()
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		r, err = q.CheckLetter(ctx, code)
		return err
	})
	if database.IsNoRows(err) {
		return r, apperr.New(http.StatusNotFound, "LETTER_UNKNOWN", "We know no letter with this code. It may be a forgery, or the address was copied incompletely.")
	}
	return r, err
}
