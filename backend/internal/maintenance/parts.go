package maintenance

import (
	"context"
	"math"
	"math/big"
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
	// PriceMinor is what one of them costs, and ValueMinor what is there is worth. The accounts do not use it.
	PriceMinor *int64 `json:"price_minor"`
	ValueMinor *int64 `json:"value_minor"`
	Status     string `json:"status"`
	Version    int32  `json:"version"`
}

func (s *Service) Parts(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []Part, err error) {
	err = s.inside(ctx, p, societyID, authorization.PartView, func(q *dbgen.Queries) (err error) {
		if err := seesStore(p, societyID); err != nil {
			return err
		}
		out, err = parts(ctx, q, societyID, nil)
		return err
	})
	return out, err
}

// seesStore lets every team look into the store of the society, but not people who only work for a club.
func seesStore(p *authorization.Principal, societyID uuid.UUID) error {
	if len(p.Departments(authorization.PartView)) > 0 {
		return nil
	}
	return p.Require(authorization.PartView, authorization.Resource{TenantID: p.TenantID, SocietyID: societyID})
}

func parts(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID, clubID *uuid.UUID) ([]Part, error) {
	rows, err := q.ListSpareParts(ctx, dbgen.ListSparePartsParams{SocietyID: societyID, ClubID: clubID})
	return httpx.Convert(rows, func(r dbgen.MaintenanceSparePart) Part {
		return Part{r.ID, r.Name, r.Unit, r.Place, r.Minimum, r.OnHand, r.PriceMinor, worth(r.OnHand, r.PriceMinor), r.Status, r.Version}
	}), err
}

// worth multiplies what is there, which is counted in thousandths, by the price. Half of one is rounded up.
func worth(onHand float64, price *int64) *int64 {
	if price == nil {
		return nil
	}
	n := new(big.Int).Mul(big.NewInt(int64(math.Round(onHand*1000))), big.NewInt(*price))
	value := n.Div(n.Add(n, big.NewInt(500)), big.NewInt(1000)).Int64()
	return &value
}

// ClubParts lists what a club has in its own store, such as the food for its restaurant.
func (s *Service) ClubParts(ctx context.Context, p *authorization.Principal, clubID uuid.UUID) (out []Part, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		c, err := inClub(ctx, q, p, clubID, authorization.PartView)
		if err != nil {
			return err
		}
		out, err = parts(ctx, q, c.SocietyID, &c.ID)
		return err
	})
	return out, err
}

func inClub(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.ClubClub, error) {
	c, err := q.GetClub(ctx, id)
	if err := found(err, p, "club", c.TenantID, c.SocietyID); err != nil {
		return c, err
	}
	at := authorization.Resource{ID: c.ID, TenantID: c.TenantID, SocietyID: c.SocietyID, ClubID: c.ID}
	return c, hide(p, p.Require(permission, at), authorization.ClubView, at, "club")
}

// reachPart checks that a part exists and may be used. That of a club is the business of the club alone.
func reachPart(err error, p *authorization.Principal, permission string, part dbgen.MaintenanceSparePart) error {
	if err := found(err, p, "part", part.TenantID, part.SocietyID); err != nil {
		return err
	}
	at := authorization.Resource{ID: part.ID, TenantID: part.TenantID, SocietyID: part.SocietyID}
	if part.ClubID != nil {
		at.ClubID = *part.ClubID
	}
	return hide(p, p.Require(permission, at), authorization.PartView, at, "part")
}

type NewPart struct {
	Name    string  `json:"name"`
	Unit    string  `json:"unit"`
	Place   *string `json:"place"`
	Minimum float64 `json:"minimum"`
	// PriceMinor can stay open.
	PriceMinor *int64 `json:"price_minor"`
}

const (
	maxQuantity = 1_000_000
	maxPrice    = 100_000_000_000
	taken       = "taken"
)

// amount rounds to what the store counts, three decimals.
func amount(x float64) float64 { return math.Round(x*1000) / 1000 }

func (in *NewPart) check() error {
	in.Name, in.Unit, in.Place, in.Minimum = strings.TrimSpace(in.Name), strings.TrimSpace(in.Unit), validate.Clean(in.Place), amount(in.Minimum)
	var v validate.Validator
	v.Text("name", in.Name, 120)
	v.Text("unit", in.Unit, 20)
	v.Optional("place", in.Place, 120)
	v.Check(in.Minimum >= 0 && in.Minimum <= maxQuantity, "minimum", "Enter a number from 0.")
	v.Check(in.PriceMinor == nil || *in.PriceMinor > 0 && *in.PriceMinor <= maxPrice, "price_minor", "Enter more than zero, or leave it empty.")
	return v.Err()
}

func partName(err error) error {
	if database.Violated(err) == "spare_parts_one_per_name" {
		return field("name", "This part is already in the list.")
	}
	return err
}

func (s *Service) AddPart(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewPart) (id uuid.UUID, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.PartManage, func(q *dbgen.Queries, _ dbgen.PlatformSociety, at authorization.Resource) (err error) {
		id, err = addPart(ctx, q, p, at.SocietyID, nil, in)
		return err
	})
	return id, err
}

func (s *Service) AddClubPart(ctx context.Context, p *authorization.Principal, clubID uuid.UUID, in NewPart) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		c, err := inClub(ctx, q, p, clubID, authorization.PartManage)
		if err != nil {
			return err
		}
		id, err = addPart(ctx, q, p, c.SocietyID, &c.ID, in)
		return err
	})
	return id, err
}

func addPart(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, societyID uuid.UUID, clubID *uuid.UUID, in NewPart) (uuid.UUID, error) {
	if err := in.check(); err != nil {
		return uuid.Nil, err
	}
	id, err := q.CreateSparePart(ctx, dbgen.CreateSparePartParams{
		TenantID: p.TenantID, SocietyID: societyID, ClubID: clubID, Name: in.Name, Unit: in.Unit, Place: in.Place, Minimum: in.Minimum, PriceMinor: in.PriceMinor,
	})
	if err != nil {
		return id, partName(err)
	}
	return id, record(ctx, q, p, "maintenance.part.create", "spare_part", societyID, id, map[string]any{"target": in.Name})
}

type PartChange struct {
	NewPart
	Status  string `json:"status"`
	Version int32  `json:"version"`
}

func (s *Service) UpdatePart(ctx context.Context, p *authorization.Principal, id uuid.UUID, in PartChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		part, err := q.LockSparePart(ctx, id)
		if err := reachPart(err, p, authorization.PartManage, part); err != nil {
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
		n, err := q.UpdateSparePart(ctx, dbgen.UpdateSparePartParams{Name: in.Name, Unit: in.Unit, Place: in.Place, Minimum: in.Minimum, PriceMinor: in.PriceMinor, Status: in.Status, ID: id, Version: in.Version})
		if err := one(n, partName(err)); err != nil {
			return err
		}
		return record(ctx, q, p, "maintenance.part.update", "spare_part", part.SocietyID, id, map[string]any{"target": in.Name, "status": in.Status, "price_minor": in.PriceMinor})
	})
}

type Movement struct {
	ID   uuid.UUID `json:"id"`
	Kind string    `json:"kind"`
	// Quantity is below zero for what left the store.
	Quantity     float64    `json:"quantity"`
	TicketID     *uuid.UUID `json:"ticket_id"`
	TicketNumber *int32     `json:"ticket_number"`
	// OrderID is the purchase that it came with.
	OrderID   *uuid.UUID `json:"order_id"`
	Note      *string    `json:"note"`
	CreatedBy *string    `json:"created_by"`
	CreatedAt time.Time  `json:"created_at"`
}

func (s *Service) Movements(ctx context.Context, p *authorization.Principal, id uuid.UUID, c httpx.Cursor) (page httpx.PageOf[Movement], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		part, err := q.LockSparePart(ctx, id)
		switch missing := found(err, p, "part", part.TenantID, part.SocietyID); {
		case missing != nil:
			return missing
		case part.ClubID == nil:
			err = seesStore(p, part.SocietyID)
		default:
			err = reachPart(nil, p, authorization.PartView, part)
		}
		if err != nil {
			return err
		}
		rows, err := q.ListStockMovements(ctx, dbgen.ListStockMovementsParams{PartID: id, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c, func(r dbgen.ListStockMovementsRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
			func(r dbgen.ListStockMovementsRow) Movement {
				return Movement{r.ID, r.Kind, r.Quantity, r.TicketID, r.TicketNumber, r.OrderID, r.Note, r.DisplayName, r.CreatedAt}
			})
		return err
	})
	return page, err
}

type NewMovement struct {
	// Kind is "received" for what came in, "taken" for what went out without a request for maintenance, and
	// "counted" for how much there really is.
	Kind     string  `json:"kind"`
	Quantity float64 `json:"quantity"`
	Note     *string `json:"note"`
}

// MovePart takes parts into the store or out of it, or corrects the amount after counting.
func (s *Service) MovePart(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewMovement, key string) (movement uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		part, err := q.LockSparePart(ctx, id)
		if err := reachPart(err, p, authorization.PartManage, part); err != nil {
			return err
		}
		in.Note, in.Quantity = validate.Clean(in.Note), amount(in.Quantity)
		var v validate.Validator
		v.OneOf("kind", in.Kind, "received", taken, "counted")
		v.Check(in.Quantity >= 0 && in.Quantity <= maxQuantity && (in.Quantity > 0 || in.Kind == "counted"), "quantity", "Enter a number above 0.")
		v.Optional("note", in.Note, 1000)
		v.Check(in.Kind != "counted" || in.Note != nil, "note", "Say why the amount was wrong.")
		if err := v.Err(); err != nil {
			return err
		}
		movement, err = once(ctx, q, p, "maintenance.part.move", key, []any{id, in}, func() (uuid.UUID, error) {
			m := dbgen.AddStockMovementParams{Kind: in.Kind, Quantity: in.Quantity, Note: in.Note}
			if in.Kind == taken {
				m.Quantity = -in.Quantity
			}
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
			SocietyID: part.SocietyID, Topic: notification.Maintenance, Title: "Running low: " + part.Name, Path: storePath(part),
			SubjectType: "spare_part", SubjectID: part.ID, Permission: authorization.PartManage, ClubID: part.ClubID,
		}); err != nil {
			return id, err
		}
	}
	return id, record(ctx, q, p, "maintenance.part.move", "spare_part", part.SocietyID, part.ID, map[string]any{
		"target": part.Name, "kind": m.Kind, "quantity": m.Quantity, "ticket_id": m.TicketID,
	})
}

func storePath(part dbgen.MaintenanceSparePart) string {
	if part.ClubID != nil {
		return "/clubs/" + part.ClubID.String() + "/stock"
	}
	return "/parts"
}

// Deliver puts what was bought into the store it was bought for, in the transaction of the delivery. The
// caller has checked who may receive it.
func Deliver(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, partID, receiptID uuid.UUID, quantity float64) error {
	part, err := q.LockSparePart(ctx, partID)
	if err != nil {
		return err
	}
	_, err = move(ctx, q, p, part, dbgen.AddStockMovementParams{Kind: "received", Quantity: quantity, GoodsReceiptID: &receiptID})
	return err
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
		if found(err, p, "", part.TenantID, part.SocietyID) != nil || part.SocietyID != t.SocietyID || part.ClubID != nil || part.Status != active {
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
