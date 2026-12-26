package integration

import (
	"context"
	"crypto/rand"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/integration/adapter"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

type Device struct {
	ID        uuid.UUID  `json:"id"`
	Kind      string     `json:"kind"`
	Name      string     `json:"name"`
	GateID    *uuid.UUID `json:"gate_id"`
	GateName  *string    `json:"gate_name"`
	Place     *string    `json:"place"`
	Direction *string    `json:"direction"`
	OpensID   *uuid.UUID `json:"opens_id"`
	OpensName *string    `json:"opens_name"`
	// Status is "waiting" until it is connected, then "working", "faulty" or "silent".
	Status     string     `json:"status"`
	Fault      *string    `json:"fault"`
	FaultSince *time.Time `json:"fault_since"`
	LastSeenAt *time.Time `json:"last_seen_at"`
	PairedAt   *time.Time `json:"paired_at"`
	AddedBy    string     `json:"added_by"`
	AddedAt    time.Time  `json:"added_at"`
	Version    int32      `json:"version"`
}

func deviceOf(d dbgen.IntegrationsDevice, gate, opens *string, by string) Device {
	return Device{
		d.ID, d.Kind, d.Name, d.GateID, gate, d.Place, d.Direction, d.OpensID, opens,
		status(d), d.Fault, d.FaultSince, d.LastSeenAt, d.PairedAt, by, d.CreatedAt, d.Version,
	}
}

func (s *Service) Devices(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []Device, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		here, err := inSociety(ctx, q, p, societyID, authorization.ConnectedView)
		if err != nil {
			return err
		}
		rows, err := q.ListConnectedDevices(ctx, dbgen.ListConnectedDevicesParams{SocietyID: societyID, Kinds: kindsFor(p, here)})
		out = httpx.Convert(rows, func(r dbgen.ListConnectedDevicesRow) Device {
			return deviceOf(r.IntegrationsDevice, r.GateName, r.OpensName, r.CreatedByName)
		})
		return err
	})
	return out, err
}

func (s *Service) Device(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Device, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := load(ctx, q, p, id, authorization.ConnectedView)
		out = deviceOf(r.IntegrationsDevice, r.GateName, r.OpensName, r.CreatedByName)
		return err
	})
	return out, err
}

// Settings are what can change about a device later.
type Settings struct {
	Name      string     `json:"name"`
	Place     *string    `json:"place"`
	Direction *string    `json:"direction"`
	OpensID   *uuid.UUID `json:"opens_id"`
}

type NewDevice struct {
	Settings
	Kind   string     `json:"kind"`
	GateID *uuid.UUID `json:"gate_id"`
}

type DeviceChange struct {
	Settings
	Version int32 `json:"version"`
}

// PairingCode is typed into the device, or into the program beside it. It is shown once.
type PairingCode struct {
	ID        uuid.UUID `json:"id"`
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expires_at"`
}

// check reads the settings of a device of some kind in its society.
func (in *Settings) check(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID, kind string, gateID *uuid.UUID, v *validate.Validator) error {
	in.Name, in.Place = strings.TrimSpace(in.Name), validate.Clean(in.Place)
	v.Text("name", in.Name, 60)
	v.Optional("place", in.Place, 80)
	v.Check(gateID != nil || in.Place != nil, "place", "Say where it is.")
	if slices.Contains(readers, kind) {
		v.OneOf("direction", deref(in.Direction), "in", "out", "both")
	} else {
		in.Direction = nil
	}
	if in.OpensID == nil {
		return nil
	}
	b, err := q.GetConnectedDevice(ctx, *in.OpensID)
	if err != nil && !database.IsNoRows(err) {
		return err
	}
	d := b.IntegrationsDevice
	fits := err == nil && d.SocietyID == societyID && d.Kind == adapter.Barrier && deref(d.GateID) == deref(gateID)
	v.Check(fits && (kind == adapter.CodeReader || kind == adapter.CardReader), "opens_id", "Choose a barrier at the same gate.")
	return nil
}

func nameTaken(err error) error {
	if database.IsUniqueViolation(err) {
		return apperr.Invalid(apperr.Detail{Field: "name", Message: "Another device has this name."})
	}
	return err
}

// AddDevice registers a device and gives the code with which it connects.
func (s *Service) AddDevice(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewDevice) (out PairingCode, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		here, err := inSociety(ctx, q, p, societyID, authorization.ConnectedManage)
		if err != nil {
			return err
		}
		var v validate.Validator
		v.OneOf("kind", in.Kind, everything...)
		if in.GateID != nil {
			g, err := q.GetGate(ctx, *in.GateID)
			if err != nil && !database.IsNoRows(err) {
				return err
			}
			v.Check(err == nil && g.SocietyID == societyID, "gate_id", "Choose a gate of this society.")
		}
		v.Check(in.GateID != nil || !slices.Contains(readers, in.Kind) && in.Kind != adapter.Barrier, "gate_id", "Choose the gate where it is.")
		if err := in.check(ctx, q, societyID, in.Kind, in.GateID, &v); err != nil {
			return err
		}
		if err := v.Err(); err != nil {
			return err
		}
		var hash []byte
		out, hash = s.newCode()
		out.ID, err = q.AddConnectedDevice(ctx, dbgen.AddConnectedDeviceParams{
			TenantID: here.TenantID, SocietyID: societyID, Kind: in.Kind, Name: in.Name, GateID: in.GateID, Place: in.Place,
			Direction: in.Direction, OpensID: in.OpensID, PairingHash: hash, PairingUntil: &out.ExpiresAt, CreatedBy: p.UserID,
		})
		if err != nil {
			return nameTaken(err)
		}
		return record(ctx, q, &p.UserID, "integrations.device.add", here.TenantID, societyID, out.ID, map[string]any{"target": in.Name, "kind": in.Kind, "gate_id": in.GateID})
	})
	return out, err
}

func (s *Service) UpdateDevice(ctx context.Context, p *authorization.Principal, id uuid.UUID, in DeviceChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := load(ctx, q, p, id, authorization.ConnectedManage)
		if err != nil {
			return err
		}
		d := r.IntegrationsDevice
		var v validate.Validator
		if err := in.check(ctx, q, d.SocietyID, d.Kind, d.GateID, &v); err != nil {
			return err
		}
		if err := v.Err(); err != nil {
			return err
		}
		n, err := q.UpdateConnectedDevice(ctx, dbgen.UpdateConnectedDeviceParams{Name: in.Name, Place: in.Place, Direction: in.Direction, OpensID: in.OpensID, ID: id, Version: in.Version})
		if err != nil {
			return nameTaken(err)
		}
		if n == 0 {
			return apperr.StaleVersion()
		}
		return record(ctx, q, &p.UserID, "integrations.device.update", d.TenantID, d.SocietyID, id, map[string]any{
			"target": in.Name, "before": Settings{d.Name, d.Place, d.Direction, d.OpensID}, "after": in.Settings,
		})
	})
}

// RemoveDevice ends the connection at once: the next message of the device is refused, even when it is on its
// way already.
func (s *Service) RemoveDevice(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := load(ctx, q, p, id, authorization.ConnectedManage)
		if err != nil {
			return err
		}
		if err := q.RemoveConnectedDevice(ctx, dbgen.RemoveConnectedDeviceParams{RemovedBy: p.UserID, ID: id}); err != nil {
			return err
		}
		if err := q.ReleaseBarrier(ctx, id); err != nil {
			return err
		}
		d := r.IntegrationsDevice
		return record(ctx, q, &p.UserID, "integrations.device.remove", d.TenantID, d.SocietyID, id, map[string]any{"target": d.Name, "kind": d.Kind})
	})
}

// NewPairingCode is for a device that was not connected in time, or that is replaced. An older one goes on until
// the new one is connected.
func (s *Service) NewPairingCode(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out PairingCode, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := load(ctx, q, p, id, authorization.ConnectedManage)
		if err != nil {
			return err
		}
		d := r.IntegrationsDevice
		var hash []byte
		out, hash = s.newCode()
		out.ID = id
		if err := q.SetPairingCode(ctx, dbgen.SetPairingCodeParams{PairingHash: hash, PairingUntil: out.ExpiresAt, ID: id}); err != nil {
			return err
		}
		return record(ctx, q, &p.UserID, "integrations.device.new_code", d.TenantID, d.SocietyID, id, map[string]any{"target": d.Name})
	})
	return out, err
}

const (
	// letters leaves out those that look like others.
	letters    = "ABCDEFGHJKMNPQRSTVWXYZ23456789"
	codeLength = 10
	codeLife   = time.Hour
)

func (s *Service) newCode() (PairingCode, []byte) {
	code := make([]byte, 0, codeLength)
	for one := make([]byte, 1); len(code) < codeLength; {
		_, _ = rand.Read(one)
		// Bytes past the last whole round would make some letters more likely.
		if i := int(one[0]); i < 256/len(letters)*len(letters) {
			code = append(code, letters[i%len(letters)])
		}
	}
	return PairingCode{Code: string(code[:5]) + "-" + string(code[5:]), ExpiresAt: time.Now().Add(codeLife)}, s.codeHash(string(code))
}

// codeHash is keyed, so that a copy of the database does not help to guess a code.
func (s *Service) codeHash(code string) []byte {
	return s.box.Fingerprint("pairing code", strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' {
			return -1
		}
		return r
	}, strings.ToUpper(code)))
}
