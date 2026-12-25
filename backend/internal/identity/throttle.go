package identity

import (
	"context"
	"encoding/hex"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/reqctx"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
)

const window = 15 * time.Minute

type limit struct {
	key string
	max int32
	// clear forgets earlier attempts once one succeeds.
	clear bool
}

// Accounts appear only as hashes: the table must not become a list of email addresses.
func account(email string) string {
	return hex.EncodeToString(secure.HashToken(strings.ToLower(email)))
}

func loginLimits(ctx context.Context, email string) []limit {
	ip, acct := reqctx.From(ctx).IP.String(), account(email)
	return []limit{
		{"login:" + acct + ":" + ip, 10, true},
		// Higher, so that one attacker cannot easily lock a user out from elsewhere.
		{"login:" + acct, 50, true},
		{"login:" + ip, 200, false},
	}
}

func resetLimits(ctx context.Context, email string) []limit {
	return []limit{{"reset:" + account(email), 5, false}, {"reset:" + reqctx.From(ctx).IP.String(), 50, false}}
}

func linkLimits(ctx context.Context) []limit {
	return []limit{{"link:" + reqctx.From(ctx).IP.String(), 50, false}}
}

func mfaLimits(userID uuid.UUID) []limit { return []limit{{"mfa:" + userID.String(), 10, true}} }

// throttle counts an attempt before it is judged, so that parallel guesses cannot slip past the limit.
// The returned function forgets the attempts after a success.
func (s *Service) throttle(ctx context.Context, limits []limit) (func(context.Context, *dbgen.Queries) error, error) {
	exceeded := false
	err := s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		for _, l := range limits {
			row, err := q.CountAuthAttempt(ctx, dbgen.CountAuthAttemptParams{Key: l.key, TimeWindow: window})
			if err != nil {
				return err
			}
			exceeded = exceeded || row.Attempts > l.max
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if exceeded {
		return nil, apperr.TooManyAttempts()
	}
	return func(ctx context.Context, q *dbgen.Queries) error {
		var keys []string
		for _, l := range limits {
			if l.clear {
				keys = append(keys, l.key)
			}
		}
		return q.ClearAuthAttempts(ctx, keys)
	}, nil
}
