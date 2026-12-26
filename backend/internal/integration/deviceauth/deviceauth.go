// Package deviceauth finds out which device is calling. A device has no session and does not know its customer, so this
// is the one place of the gateway that looks across customers, and it does nothing else. See ADR-0028.
package deviceauth

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/reqctx"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
)

// ErrUnknown is the same for a device that never existed, one that was removed and a wrong signature.
var ErrUnknown = apperr.New(http.StatusUnauthorized, "DEVICE_UNKNOWN", "This device is not connected here. Connect it with a new code.")

// ErrNotInUse is for a society whose account is suspended. The device keeps what it has and tries again.
var ErrNotInUse = apperr.New(http.StatusForbidden, "NOT_IN_USE", "This society is not in use now.")

const (
	attempts = 20
	window   = 15 * time.Minute
)

type Service struct{ db *database.DB }

func New(db *database.DB) Service { return Service{db} }

// Device is the one whose key signed a message.
type Device struct{ ID, TenantID, SocietyID uuid.UUID }

func (s Service) Identify(ctx context.Context, id uuid.UUID, message, signature []byte) (Device, error) {
	var row dbgen.IdentifyDeviceRow
	err := s.db.SystemTx(ctx, func(q *dbgen.Queries) (err error) {
		row, err = q.IdentifyDevice(ctx, id)
		return err
	})
	if database.IsNoRows(err) || err == nil && secure.VerifySignature(row.PublicKey, message, signature) != nil {
		return Device{}, ErrUnknown
	}
	if err == nil && !row.Active {
		err = ErrNotInUse
	}
	return Device{row.ID, row.TenantID, row.SocietyID}, err
}

// Pair gives the device that waits for a code its key. The code works once.
func (s Service) Pair(ctx context.Context, codeHash, publicKey []byte) (d dbgen.IntegrationsDevice, err error) {
	// Counted before it is judged, and for the address, because nothing else is known yet.
	tooMany := false
	if err := s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		row, err := q.CountAuthAttempt(ctx, dbgen.CountAuthAttemptParams{Key: "pair:" + reqctx.From(ctx).IP.String(), TimeWindow: window})
		tooMany = row.Attempts > attempts
		return err
	}); err != nil {
		return d, err
	}
	if tooMany {
		return d, apperr.TooManyAttempts()
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		if d, err = q.FindDeviceByPairingCode(ctx, codeHash); err != nil {
			return err
		}
		return q.PairDevice(ctx, dbgen.PairDeviceParams{PublicKey: publicKey, ID: d.ID})
	})
	if database.IsNoRows(err) {
		err = apperr.Conflict("CODE_UNKNOWN", "This code is not valid. It works once, and for one hour.")
	}
	return d, err
}
