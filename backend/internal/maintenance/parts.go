package maintenance

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// Part is something kept in the store for repairs.
type Part struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Unit  string    `json:"unit"`
	Place *string   `json:"place"`
	// Minimum is the amount below which someone is told to buy more.
	Minimum float64 `json:"minimum"`
	OnHand  float64 `json:"on_hand"`
	Status  string  `json:"status"`
	Version int32   `json:"version"`
}

func (s *Service) Parts(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []Part, err error) {
	err = s.inside(ctx, p, societyID, authorization.PartView, func(q *dbgen.Queries) error {
		rows, err := q.ListSpareParts(ctx, societyID)
		out = httpx.Convert(rows, func(r dbgen.MaintenanceSparePart) Part {
			return Part{r.ID, r.Name, r.Unit, r.Place, r.Minimum, r.OnHand, r.Status, r.Version}
		})
		return err
	})
	return out, err
}

type NewPart struct {
	Name    string  `json:"name"`
	Unit    string  `json:"unit"`
	Place   *string `json:"place"`
	Minimum float64 `json:"minimum"`
}

const maxQuantity = 1_000_000

// amount rounds to what the store counts, three decimals.
func amount(x float64) float64 { return math.Round(x*1000) / 1000 }

func (in *NewPart) check() error {
	in.Name, in.Unit, in.Place, in.Minimum = strings.TrimSpace(in.Name), strings.TrimSpace(in.Unit), validate.Clean(in.Place), amount(in.Minimum)
	var v validate.Validator
	v.Text("name", in.Name, 120)
	v.Text("unit", in.Unit, 20)
	v.Optional("place", in.Place, 120)
	v.Check(in.Minimum >= 0 && in.Minimum <= maxQuantity, "minimum", "Enter a number from 0.")
	return v.Err()
}

func partName(err error) error {
	if database.Violated(err) == "spare_parts_one_per_name" {
		return field("name", "This part is already in the list.")
	}
	return err
}

func (s *Service) AddPart(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewPart) (id uuid.UUID, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.PartManage, func(q *dbgen.Queries, _ dbgen.PlatformSociety, at authorization.Resource) error {
		if err := in.check(); err != nil {
			return err
		}
		id, err = q.CreateSparePart(ctx, dbgen.CreateSparePartParams{TenantID: at.TenantID, SocietyID: societyID, Name: in.Name, Unit: in.Unit, Place: in.Place, Minimum: in.Minimum})
		if err != nil {
			return partName(err)
		}
		return record(ctx, q, p, "maintenance.part.create", "spare_part", societyID, id, map[string]any{"target": in.Name})
	})
	return id, err
}

type PartChange struct {
	NewPart
	Status  string `json:"status"`
	Version int32  `json:"version"`
}

func (s *Service) UpdatePart(ctx context.Context, p *authorization.Principal, id uuid.UUID, in PartChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		part, err := q.LockSparePart(ctx, id)
		if err := reach(err, p, authorization.PartManage, "part", id, part.TenantID, part.SocietyID); err != nil {
			return err
		}
		var v validate.Validator
		v.OneOf("status", in.Status, active, "retired")
		if err := v.Err(); err != nil {
			return err
		}
		if err := in.check(); err != nil {
			return err
		}
		n, err := q.UpdateSparePart(ctx, dbgen.UpdateSparePartParams{Name: in.Name, Unit: in.Unit, Place: in.Place, Minimum: in.Minimum, Status: in.Status, ID: id, Version: in.Version})
		if err := one(n, partName(err)); err != nil {
			return err
		}
		return record(ctx, q, p, "maintenance.part.update", "spare_part", part.SocietyID, id, map[string]any{"target": in.Name, "status": in.Status})
	})
}

type Movement struct {
	ID   uuid.UUID `json:"id"`
	Kind string    `json:"kind"`
	// Quantity is below zero for what left the store.
	Quantity     float64    `json:"quantity"`
	TicketID     *uuid.UUID `json:"ticket_id"`
	TicketNumber *int32     `json:"ticket_number"`
	Note         *string    `json:"note"`
	CreatedBy    *string    `json:"created_by"`
	CreatedAt    time.Time  `json:"created_at"`
}

func (s *Service) Movements(ctx context.Context, p *authorization.Principal, id uuid.UUID, c httpx.Cursor) (page httpx.PageOf[Movement], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		part, err := q.LockSparePart(ctx, id)
		if err := found(err, p, "part", part.TenantID, part.SocietyID); err != nil {
			return err
		}
		if err := p.RequireSomewhere(authorization.PartView); err != nil {
			return err
		}
		rows, err := q.ListStockMovements(ctx, dbgen.ListStockMovementsParams{PartID: id, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c, func(r dbgen.ListStockMovementsRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
			func(r dbgen.ListStockMovementsRow) Movement {
				return Movement{r.ID, r.Kind, r.Quantity, r.TicketID, r.TicketNumber, r.Note, r.DisplayName, r.CreatedAt}
			})
		return err
	})
	return page, err
}

type NewMovement struct {
	// Kind is "received" for what came in and "counted" for how much there really is.
	Kind     string  `json:"kind"`
	Quantity float64 `json:"quantity"`
	Note     *string `json:"note"`
}

// MovePart takes parts into the store, or corrects the amount after counting.
func (s *Service) MovePart(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewMovement, key string) (movement uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		part, err := q.LockSparePart(ctx, id)
		if err := reach(err, p, authorization.PartManage, "part", id, part.TenantID, part.SocietyID); err != nil {
			return err
		}
		in.Note, in.Quantity = validate.Clean(in.Note), amount(in.Quantity)
		var v validate.Validator
		v.OneOf("kind", in.Kind, "received", "counted")
		v.Check(in.Quantity >= 0 && in.Quantity <= maxQuantity && (in.Quantity > 0 || in.Kind == "counted"), "quantity", "Enter a number above 0.")
		v.Optional("note", in.Note, 1000)
		v.Check(in.Kind != "counted" || in.Note != nil, "note", "Say why the amount was wrong.")
		if err := v.Err(); err != nil {
			return err
		}
		movement, err = once(ctx, q, p, "maintenance.part.move", key, []any{id, in}, func() (uuid.UUID, error) {
			m := dbgen.AddStockMovementParams{Kind: in.Kind, Quantity: in.Quantity, Note: in.Note}
			if in.Kind == "counted" {
				if m.Kind, m.Quantity = "corrected", amount(in.Quantity-part.OnHand); m.Quantity == 0 {
					return uuid.Nil, field("quantity", "This is the amount that is already recorded.")
				}
			}
			return move(ctx, q, p, part, m)
		})
		return err
	})
	return movement, err
}

// move changes how much of a part there is. The caller holds its lock.
func move(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, part dbgen.MaintenanceSparePart, m dbgen.AddStockMovementParams) (uuid.UUID, error) {
	if amount(part.OnHand+m.Quantity) < 0 {
		return uuid.Nil, apperr.Conflict("NOT_ENOUGH", "There is not that much in the store.")
	}
	now, err := q.MoveStock(ctx, dbgen.MoveStockParams{Quantity: m.Quantity, ID: part.ID})
	if err != nil {
		return uuid.Nil, err
	}
	m.TenantID, m.SocietyID, m.PartID, m.CreatedBy = part.TenantID, part.SocietyID, part.ID, p.UserID
	id, err := q.AddStockMovement(ctx, m)
	if err != nil {
		return id, err
	}
	if part.OnHand >= part.Minimum && now < part.Minimum {
		if err := notification.Announce(ctx, q, part.TenantID, notification.Announcement{
			SocietyID: part.SocietyID, Topic: notification.Maintenance, Title: "Running low: " + part.Name, Path: "/parts",
			SubjectType: "spare_part", SubjectID: part.ID, Permission: authorization.PartManage,
		}); err != nil {
			return id, err
		}
	}
	return id, record(ctx, q, p, "maintenance.part.move", "spare_part", part.SocietyID, part.ID, map[string]any{
		"target": part.Name, "kind": m.Kind, "quantity": m.Quantity, "ticket_id": m.TicketID,
	})
}

type PartUse struct {
	PartID   uuid.UUID `json:"part_id"`
	Quantity float64   `json:"quantity"`
	// Returned is set for parts that go back into the store unused.
	Returned bool `json:"returned"`
}

// UsePart takes parts for a request out of the store.
func (s *Service) UsePart(ctx context.Context, p *authorization.Principal, id uuid.UUID, in PartUse, key string) (movement uuid.UUID, err error) {
	err = s.take(ctx, p, id, toLog, func(q *dbgen.Queries, t *ticket) error {
		in.Quantity = amount(in.Quantity)
		var v validate.Validator
		v.Check(in.Quantity > 0 && in.Quantity <= maxQuantity, "quantity", "Enter a number above 0.")
		if err := v.Err(); err != nil {
			return err
		}
		part, err := q.LockSparePart(ctx, in.PartID)
		if found(err, p, "", part.TenantID, part.SocietyID) != nil || part.SocietyID != t.SocietyID || part.Status != active {
			return field("part_id", "Choose a part.")
		}
		movement, err = once(ctx, q, p, "maintenance.ticket.use_part", key, []any{id, in}, func() (uuid.UUID, error) {
			m := dbgen.AddStockMovementParams{Kind: "used", Quantity: -in.Quantity, TicketID: &id}
			if in.Returned {
				used, err := q.UsedOnTicket(ctx, dbgen.UsedOnTicketParams{TicketID: &id, PartID: part.ID})
				if err != nil {
					return uuid.Nil, err
				}
				if in.Quantity > used {
					return uuid.Nil, field("quantity", "More would come back than was taken for this work.")
				}
				m.Kind, m.Quantity = "returned", in.Quantity
			}
			return move(ctx, q, p, part, m)
		})
		return err
	})
	return movement, err
}
