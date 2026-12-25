package security

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

type Parcel struct {
	ID          uuid.UUID  `json:"id"`
	UnitCode    string     `json:"unit_code"`
	GateName    string     `json:"gate_name"`
	Carrier     string     `json:"carrier"`
	Description *string    `json:"description"`
	Status      string     `json:"status"`
	ReceivedAt  time.Time  `json:"received_at"`
	ClosedAt    *time.Time `json:"closed_at"`
	// ClosingNote says who took it, or why it went back.
	ClosingNote *string `json:"closing_note"`
}

func listParcels(ctx context.Context, q *dbgen.Queries, in dbgen.ListParcelsParams, c httpx.Cursor) (httpx.PageOf[Parcel], error) {
	in.BeforeAt, in.BeforeID, in.RowLimit = c.BeforeAt, c.BeforeID, c.Fetch()
	rows, err := q.ListParcels(ctx, in)
	return httpx.NewPage(rows, c,
		func(r dbgen.ListParcelsRow) (time.Time, uuid.UUID) { return r.ReceivedAt, r.ID },
		func(r dbgen.ListParcelsRow) Parcel {
			return Parcel{r.ID, r.UnitCode, r.GateName, r.Carrier, r.Description, r.Status, r.ReceivedAt, r.ClosedAt, r.ClosingNote}
		}), err
}

// Parcels lists parcels, newest first. A resident gets those for their household.
func (s *Service) Parcels(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[Parcel], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		onlyFor, err := ownOrAll(ctx, q, p, societyID, authorization.ParcelView)
		if err != nil {
			return err
		}
		page, err = listParcels(ctx, q, dbgen.ListParcelsParams{SocietyID: societyID, OnlyFor: onlyFor}, c)
		return err
	})
	return page, err
}

// GateParcels lists what waits at one gate.
func (s *Service) GateParcels(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[Parcel], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		g, err := loadGate(ctx, q, p, gateID, authorization.ParcelView)
		if err != nil {
			return err
		}
		page, err = listParcels(ctx, q, dbgen.ListParcelsParams{SocietyID: g.SocietyID, GateID: &gateID}, c)
		return err
	})
	return page, err
}

type NewParcel struct {
	UnitID      uuid.UUID `json:"unit_id"`
	Carrier     string    `json:"carrier"`
	Description *string   `json:"description"`
}

func (s *Service) ReceiveParcel(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, in NewParcel, key string) (id uuid.UUID, err error) {
	err = s.atTheGate(ctx, p, gateID, authorization.ParcelRecord, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		in.Carrier, in.Description = strings.TrimSpace(in.Carrier), validate.Clean(in.Description)
		var v validate.Validator
		v.Text("carrier", in.Carrier, 80)
		v.Optional("description", in.Description, 200)
		if err := v.Err(); err != nil {
			return err
		}
		id, err = idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: "security.parcel.receive", TenantID: &p.TenantID, ActorID: p.UserID, Input: []any{gateID, in}},
			func() (uuid.UUID, error) {
				people, err := s.unitOf(ctx, q, g, in.UnitID)
				if err != nil {
					return uuid.Nil, err
				}
				id, err := q.CreateParcel(ctx, dbgen.CreateParcelParams{
					TenantID: g.TenantID, SocietyID: g.SocietyID, UnitID: in.UnitID, HouseholdSince: people.since(), GateID: g.ID,
					Carrier: in.Carrier, Description: in.Description, ReceivedBy: p.UserID,
				})
				if err != nil {
					return id, err
				}
				if err := tell(ctx, q, notification.Announcement{
					SocietyID: g.SocietyID, Title: "A parcel is waiting for you at the gate", Path: "/parcels", SubjectType: "parcel", SubjectID: id, Except: p.UserID,
				}, g.TenantID, people.logins()); err != nil {
					return id, err
				}
				return id, record(ctx, q, p, "security.parcel.receive", "parcel", g.SocietyID, id, map[string]any{"unit_id": in.UnitID, "gate_id": g.ID})
			})
		return err
	})
	return id, err
}

type ParcelHandover struct {
	To string `json:"to"`
}

func (s *Service) HandOverParcel(ctx context.Context, p *authorization.Principal, id uuid.UUID, in ParcelHandover) error {
	return s.closeParcel(ctx, p, id, "handed_over", "to", in.To)
}

type ParcelReturn struct {
	Reason string `json:"reason"`
}

func (s *Service) ReturnParcel(ctx context.Context, p *authorization.Principal, id uuid.UUID, in ParcelReturn) error {
	return s.closeParcel(ctx, p, id, "returned", "reason", in.Reason)
}

func (s *Service) closeParcel(ctx context.Context, p *authorization.Principal, id uuid.UUID, status, field, note string) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		missing := apperr.NotFound("parcel")
		pc, err := q.GetParcel(ctx, id)
		if database.IsNoRows(err) || err == nil && outside(p, pc.TenantID, pc.SocietyID) {
			return missing
		}
		if err != nil {
			return err
		}
		at := authorization.Resource{ID: id, TenantID: pc.TenantID, SocietyID: pc.SocietyID, GateID: pc.GateID}
		if err := p.Require(authorization.ParcelRecord, at); err != nil {
			return hide(p, err, authorization.ParcelView, at, "parcel")
		}
		if _, _, err := onDuty(ctx, q, p, pc.GateID, authorization.ParcelRecord); err != nil {
			return err
		}
		note = strings.TrimSpace(note)
		var v validate.Validator
		v.Text(field, note, 200)
		if err := v.Err(); err != nil {
			return err
		}
		n, err := q.CloseParcel(ctx, dbgen.CloseParcelParams{Status: status, ClosedBy: p.UserID, ClosingNote: note, ID: id})
		if err != nil {
			return err
		}
		if n == 0 {
			return apperr.Conflict("PARCEL_GONE", "This parcel is no longer at the gate.")
		}
		return record(ctx, q, p, "security.parcel."+status, "parcel", pc.SocietyID, id, map[string]any{"gate_id": pc.GateID})
	})
}
