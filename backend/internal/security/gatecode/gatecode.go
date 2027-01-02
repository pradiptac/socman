// Package gatecode finds out at which gate a visitor stands who scanned the code there. A visitor has no session and does
// not know the customer, so this is the one place of the gate that looks across customers, and it does nothing else. It also
// finds the pass of a visitor who opens the link to the code of the day. See ADR-0071 and ADR-0074.
package gatecode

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
	// perNetwork is generous, because all phones of one company can share an address.
	perNetwork = 30
	perGate    = 40
	// perNetworkDaily is higher: these visitors come every day, and their page asks again by itself.
	perNetworkDaily = 120
)

type Service struct{ db *database.DB }

func New(db *database.DB) Service { return Service{db} }

// Find returns the gate of a code. Asking also counts for the gate, whoever does it.
func (s Service) Find(ctx context.Context, token string, asking bool) (g dbgen.FindGateByAskCodeRow, err error) {
	// Counted before it is judged.
	kind := "gate-look:"
	if asking {
		kind = "gate-ask:"
	}
	if err := s.count(ctx, kind+reqctx.From(ctx).Network(), perNetwork); err != nil {
		return g, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		g, err = q.FindGateByAskCode(ctx, secure.HashToken(token))
		return err
	})
	if database.IsNoRows(err) {
		return g, apperr.New(http.StatusNotFound, "CODE_UNKNOWN", "This code is no longer in use. Talk to the guard.")
	}
	if err == nil && asking {
		err = s.count(ctx, kind+g.ID.String(), perGate)
	}
	return g, err
}

// FindDaily returns the pass whose visitor gets a new code each day.
func (s Service) FindDaily(ctx context.Context, token string) (r dbgen.FindDailyPassRow, err error) {
	if err := s.count(ctx, "day-code:"+reqctx.From(ctx).Network(), perNetworkDaily); err != nil {
		return r, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		r, err = q.FindDailyPass(ctx, secure.HashToken(token))
		return err
	})
	if database.IsNoRows(err) {
		err = NoDaily()
	}
	return r, err
}

// NoDaily does not say why: whoever has the link may not be meant to know.
func NoDaily() error {
	return apperr.New(http.StatusNotFound, "CODE_UNKNOWN", "This link no longer works. Ask the person who invited you.")
}

func (s Service) count(ctx context.Context, key string, most int32) error {
	tooMany := false
	err := s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		row, err := q.CountAuthAttempt(ctx, dbgen.CountAuthAttemptParams{Key: key, TimeWindow: window})
		tooMany = row.Attempts > most
		return err
	})
	if err == nil && tooMany {
		err = apperr.New(http.StatusTooManyRequests, "TOO_MANY_ASKS", "Too many people have asked in the last minutes. Talk to the guard.")
	}
	return err
}
