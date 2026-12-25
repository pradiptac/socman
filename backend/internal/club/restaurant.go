package club

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

type NewDish struct {
	Section     string  `json:"section"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	PriceMinor  int64   `json:"price_minor"`
}

type Dish struct {
	ID uuid.UUID `json:"id"`
	NewDish
	Status  string `json:"status"`
	Version int32  `json:"version"`
}

func (s *Service) Menu(ctx context.Context, p *authorization.Principal, facilityID uuid.UUID) (out []Dish, err error) {
	err = s.inFacility(ctx, p, facilityID, authorization.ClubView, func(q *dbgen.Queries, _ dbgen.ClubClub, _ dbgen.ClubFacility) error {
		rows, err := q.ListMenu(ctx, facilityID)
		out = httpx.Convert(rows, func(m dbgen.ClubMenuItem) Dish {
			return Dish{m.ID, NewDish{m.Section, m.Name, m.Description, m.PriceMinor}, m.Status, m.Version}
		})
		return err
	})
	return out, err
}

func (in *NewDish) check(v *validate.Validator) {
	in.Section, in.Name, in.Description = strings.TrimSpace(in.Section), strings.TrimSpace(in.Name), validate.Clean(in.Description)
	v.Text("section", in.Section, 60)
	v.Text("name", in.Name, 120)
	v.Optional("description", in.Description, 300)
	amount(v, "price_minor", in.PriceMinor)
}

func explainDish(err error) error {
	if database.Violated(err) == "menu_items_one_per_name" {
		return accounting.Field("name", "This is already on the menu.")
	}
	return err
}

func (s *Service) AddMenuItem(ctx context.Context, p *authorization.Principal, facilityID uuid.UUID, in NewDish) (id uuid.UUID, err error) {
	err = s.inFacility(ctx, p, facilityID, authorization.ClubManage, func(q *dbgen.Queries, c dbgen.ClubClub, f dbgen.ClubFacility) error {
		if f.Kind != restaurant {
			return apperr.NotFound("restaurant")
		}
		var v validate.Validator
		in.check(&v)
		if err := v.Err(); err != nil {
			return err
		}
		id, err = q.AddMenuItem(ctx, dbgen.AddMenuItemParams{Section: in.Section, Name: in.Name, Description: in.Description, PriceMinor: in.PriceMinor, FacilityID: facilityID})
		if err != nil {
			return explainDish(err)
		}
		return record(ctx, q, p.UserID, c, "menu.add", "menu_item", id, in.Name, map[string]any{"price_minor": in.PriceMinor})
	})
	return id, err
}

type DishChange struct {
	NewDish
	Status  string `json:"status"`
	Version int32  `json:"version"`
}

func (s *Service) UpdateMenuItem(ctx context.Context, p *authorization.Principal, id uuid.UUID, in DishChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		m, err := q.GetMenuItem(ctx, id)
		if err := accounting.Found(err, "dish"); err != nil {
			return err
		}
		_, c, err := loadFacility(ctx, q, p, m.FacilityID, authorization.ClubManage)
		if err != nil {
			return err
		}
		var v validate.Validator
		in.check(&v)
		v.OneOf("status", in.Status, active, "sold_out", "removed")
		if err := v.Err(); err != nil {
			return err
		}
		if err := accounting.One(q.UpdateMenuItem(ctx, dbgen.UpdateMenuItemParams{
			Section: in.Section, Name: in.Name, Description: in.Description, PriceMinor: in.PriceMinor, Status: in.Status, ID: id, Version: in.Version,
		})); err != nil {
			return explainDish(err)
		}
		return record(ctx, q, p.UserID, c, "menu.update", "menu_item", id, in.Name, map[string]any{"price_minor": in.PriceMinor, "status": in.Status})
	})
}

type OrderItem struct {
	ID         uuid.UUID `json:"id"`
	Status     string    `json:"status"`
	Restaurant string    `json:"restaurant"`
	Table      *string   `json:"table"`
	// Customer is the member or whoever it is for.
	Customer     string    `json:"customer"`
	MemberNumber *int32    `json:"member_number"`
	TotalMinor   int64     `json:"total_minor"`
	OpenMinor    int64     `json:"open_minor"`
	CreatedAt    time.Time `json:"created_at"`
}

func customer(member, other *string) string {
	if member != nil {
		return *member
	}
	if other != nil {
		return *other
	}
	return "Guest"
}

func (s *Service) getOrders(rec endpoint.Record) httpx.HandlerFunc {
	return paged(rec, func(r *http.Request, p *authorization.Principal, id uuid.UUID, at httpx.Cursor) (page httpx.PageOf[OrderItem], err error) {
		ctx := r.Context()
		err = s.within(ctx, p, id, authorization.ClubOrderManage, func(q *dbgen.Queries, _ dbgen.ClubClub) error {
			rows, err := q.ListOrders(ctx, dbgen.ListOrdersParams{
				ClubID: id, Open: r.URL.Query().Get("open") == "true", BeforeAt: at.BeforeAt, BeforeID: at.BeforeID, RowLimit: at.Fetch(),
			})
			page = httpx.NewPage(rows, at,
				func(o dbgen.ListOrdersRow) (time.Time, uuid.UUID) { return o.CreatedAt, o.ID },
				func(o dbgen.ListOrdersRow) OrderItem {
					return OrderItem{o.ID, o.Status, o.FacilityName, o.TableName, customer(o.MemberName, o.Customer), o.MemberNumber, o.TotalMinor, o.OpenMinor, o.CreatedAt}
				})
			return err
		})
		return page, err
	})
}

// Wanted is how many of a dish were ordered.
type Wanted struct {
	MenuItemID uuid.UUID `json:"menu_item_id"`
	Quantity   int16     `json:"quantity"`
}

type OrderedDish struct {
	Wanted
	Name       string `json:"name"`
	PriceMinor int64  `json:"price_minor"`
}

type Order struct {
	OrderItem
	ClubID       uuid.UUID     `json:"club_id"`
	FacilityID   uuid.UUID     `json:"facility_id"`
	Currency     string        `json:"currency"`
	ResourceID   *uuid.UUID    `json:"resource_id"`
	MembershipID *uuid.UUID    `json:"membership_id"`
	CustomerName *string       `json:"customer_name"`
	Note         *string       `json:"note"`
	Items        []OrderedDish `json:"items"`
	BillID       *uuid.UUID    `json:"bill_id"`
	BillNumber   *int32        `json:"bill_number"`
	Reason       *string       `json:"reason"`
	TakenBy      string        `json:"taken_by"`
	Version      int32         `json:"version"`
}

func loadOrder(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (dbgen.GetOrderRow, dbgen.ClubClub, error) {
	o, err := q.GetOrder(ctx, id)
	if err := accounting.Found(err, "order"); err != nil {
		return o, dbgen.ClubClub{}, err
	}
	c, err := reach(ctx, q, p, o.ClubOrder.ClubID, authorization.ClubOrderManage, authorization.ClubOrderManage, "order")
	return o, c, err
}

func (s *Service) Order(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Order, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, c, err := loadOrder(ctx, q, p, id)
		if err != nil {
			return err
		}
		society, err := q.GetSociety(ctx, c.SocietyID)
		if err != nil {
			return err
		}
		o := r.ClubOrder
		out = Order{
			OrderItem: OrderItem{
				ID: id, Status: o.Status, Restaurant: r.FacilityName, Table: r.TableName, Customer: customer(r.MemberName, o.Customer),
				MemberNumber: r.MemberNumber, OpenMinor: r.OpenMinor, CreatedAt: o.CreatedAt,
			},
			ClubID: c.ID, FacilityID: o.FacilityID, Currency: society.Currency, ResourceID: o.ResourceID, MembershipID: o.MembershipID,
			CustomerName: o.Customer, Note: o.Note, BillID: o.BillID, BillNumber: r.BillNumber, Reason: o.Reason, TakenBy: r.CreatedByName, Version: o.Version,
		}
		items, err := q.ListOrderItems(ctx, id)
		out.Items = httpx.Convert(items, func(i dbgen.ClubOrderItem) OrderedDish {
			out.TotalMinor += i.PriceMinor * int64(i.Quantity)
			return OrderedDish{Wanted{i.MenuItemID, i.Quantity}, i.Name, i.PriceMinor}
		})
		return err
	})
	return out, err
}

type NewOrder struct {
	// ResourceID is the table. Without it the food is taken away.
	ResourceID *uuid.UUID `json:"resource_id"`
	// MembershipID is the member who pays. Otherwise CustomerName can say who it is for.
	MembershipID *uuid.UUID `json:"membership_id"`
	CustomerName *string    `json:"customer_name"`
	Note         *string    `json:"note"`
	Items        []Wanted   `json:"items"`
}

func (in *NewOrder) check(ctx context.Context, q *dbgen.Queries, c dbgen.ClubClub, facilityID uuid.UUID) error {
	in.CustomerName, in.Note = validate.Clean(in.CustomerName), validate.Clean(in.Note)
	var v validate.Validator
	v.Optional("customer_name", in.CustomerName, 120)
	v.Optional("note", in.Note, 300)
	v.Check(len(in.Items) > 0 && len(in.Items) <= 100, "items", "Add something to the order.")
	seen := map[uuid.UUID]bool{}
	for _, i := range in.Items {
		v.Check(i.Quantity >= 1 && i.Quantity <= 500, "items", "Enter how many of each, from 1 to 500.")
		v.Check(!seen[i.MenuItemID], "items", "Each dish can only be there once.")
		seen[i.MenuItemID] = true
	}
	if err := v.Err(); err != nil {
		return err
	}
	if in.ResourceID != nil {
		tables, err := q.ListResources(ctx, facilityID)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(tables, func(r dbgen.ClubResource) bool { return r.ID == *in.ResourceID && r.Status == active }) {
			return accounting.Field("resource_id", "Choose a table from the list.")
		}
	}
	if in.MembershipID != nil {
		m, err := q.GetClubMembership(ctx, *in.MembershipID)
		if database.IsNoRows(err) || err == nil && (m.ClubMembership.ClubID != c.ID || m.ClubStanding.State != current) {
			return accounting.Field("membership_id", "This membership does not count today. Take the order for a guest instead.")
		}
		if err != nil {
			return err
		}
		in.CustomerName = nil
	}
	return nil
}

// serve writes what was ordered. Dishes that were there keep the price they had.
func serve(ctx context.Context, q *dbgen.Queries, orderID, facilityID uuid.UUID, items []Wanted) error {
	had, err := q.ListOrderItems(ctx, orderID)
	if err != nil {
		return err
	}
	if err := q.ClearOrderItems(ctx, orderID); err != nil {
		return err
	}
	for _, w := range items {
		row := dbgen.AddOrderItemParams{MenuItemID: w.MenuItemID, Quantity: w.Quantity, OrderID: orderID}
		if i := slices.IndexFunc(had, func(x dbgen.ClubOrderItem) bool { return x.MenuItemID == w.MenuItemID }); i >= 0 {
			row.Name, row.PriceMinor = had[i].Name, had[i].PriceMinor
		} else {
			m, err := q.GetMenuItem(ctx, w.MenuItemID)
			if database.IsNoRows(err) || err == nil && (m.FacilityID != facilityID || m.Status != active) {
				return accounting.Field("items", "Something in this order is not on the menu, or sold out.")
			}
			if err != nil {
				return err
			}
			row.Name, row.PriceMinor = m.Name, m.PriceMinor
		}
		if err := q.AddOrderItem(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) AddOrder(ctx context.Context, p *authorization.Principal, facilityID uuid.UUID, in NewOrder, key string) (id uuid.UUID, err error) {
	err = s.inFacility(ctx, p, facilityID, authorization.ClubOrderManage, func(q *dbgen.Queries, c dbgen.ClubClub, f dbgen.ClubFacility) error {
		id, err = accounting.Once(ctx, q, p, "club.order.create", key, []any{facilityID, in}, func() (uuid.UUID, error) {
			if err := running(c); err != nil {
				return uuid.Nil, err
			}
			if f.Kind != restaurant || f.Status != active {
				return uuid.Nil, apperr.NotFound("restaurant")
			}
			if err := in.check(ctx, q, c, facilityID); err != nil {
				return uuid.Nil, err
			}
			o, err := q.CreateOrder(ctx, dbgen.CreateOrderParams{
				ResourceID: in.ResourceID, MembershipID: in.MembershipID, Customer: in.CustomerName, Note: in.Note, CreatedBy: p.UserID, FacilityID: facilityID,
			})
			if err != nil {
				return uuid.Nil, err
			}
			if err := serve(ctx, q, o.ID, facilityID, in.Items); err != nil {
				return uuid.Nil, err
			}
			return o.ID, record(ctx, q, p.UserID, c, "order.create", "club_order", o.ID, f.Name, nil)
		})
		return err
	})
	return id, err
}

// changeOrder runs fn on an order that is still open.
func (s *Service) changeOrder(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, dbgen.ClubClub, dbgen.GetOrderRow) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, _, err := loadOrder(ctx, q, p, id); err != nil {
			return err
		}
		if _, err := q.LockOrder(ctx, id); err != nil {
			return err
		}
		o, c, err := loadOrder(ctx, q, p, id)
		if err != nil {
			return err
		}
		if o.ClubOrder.Status != open {
			return apperr.Conflict("INVALID_TRANSITION", "This order is already billed or cancelled.")
		}
		return fn(q, c, o)
	})
}

type OrderChange struct {
	NewOrder
	Version int32 `json:"version"`
}

func (s *Service) UpdateOrder(ctx context.Context, p *authorization.Principal, id uuid.UUID, in OrderChange) error {
	return s.changeOrder(ctx, p, id, func(q *dbgen.Queries, c dbgen.ClubClub, o dbgen.GetOrderRow) error {
		facility := o.ClubOrder.FacilityID
		if err := in.check(ctx, q, c, facility); err != nil {
			return err
		}
		if err := accounting.One(q.UpdateOrder(ctx, dbgen.UpdateOrderParams{
			ResourceID: in.ResourceID, MembershipID: in.MembershipID, Customer: in.CustomerName, Note: in.Note, ID: id, Version: in.Version,
		})); err != nil {
			return err
		}
		if err := serve(ctx, q, id, facility, in.Items); err != nil {
			return err
		}
		return record(ctx, q, p.UserID, c, "order.update", "club_order", id, o.FacilityName, nil)
	})
}

type OrderVersion struct {
	Version int32 `json:"version"`
}

// BillOrder closes an order. Members can pay with their other bills; everyone else pays at once.
func (s *Service) BillOrder(ctx context.Context, p *authorization.Principal, id uuid.UUID, in OrderVersion) error {
	return s.changeOrder(ctx, p, id, func(q *dbgen.Queries, c dbgen.ClubClub, o dbgen.GetOrderRow) error {
		if in.Version != o.ClubOrder.Version {
			return apperr.StaleVersion()
		}
		items, err := q.ListOrderItems(ctx, id)
		if err != nil {
			return err
		}
		today, err := accounting.Today(ctx, q, c.SocietyID)
		if err != nil {
			return err
		}
		title := o.FacilityName
		if o.TableName != nil {
			title += ", " + *o.TableName
		}
		n := newBill{
			kind: accounting.Restaurant, membership: o.ClubOrder.MembershipID, to: customer(o.MemberName, o.ClubOrder.Customer), title: title, due: today,
			lines: httpx.Convert(items, func(i dbgen.ClubOrderItem) line {
				return line{i.Name, int(i.Quantity), i.PriceMinor * int64(i.Quantity)}
			}),
		}
		if n.membership != nil {
			m, err := q.GetClubMembership(ctx, *n.membership)
			if err != nil {
				return err
			}
			if !m.ClubStanding.Blocked {
				n.due = accounting.Day(today.Time.AddDate(0, 0, int(c.DueDays)))
			}
		}
		bill, err := charge(ctx, q, p.UserID, c, n)
		if err != nil {
			return err
		}
		if err := q.BillOrder(ctx, dbgen.BillOrderParams{BillID: bill, ID: id}); err != nil {
			return err
		}
		return record(ctx, q, p.UserID, c, "order.bill", "club_order", id, fmt.Sprintf("%s for %s", title, n.to), nil)
	})
}

func (s *Service) CancelOrder(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.changeOrder(ctx, p, id, func(q *dbgen.Queries, c dbgen.ClubClub, o dbgen.GetOrderRow) error {
		if err := in.Check(); err != nil {
			return err
		}
		if err := q.CancelOrder(ctx, dbgen.CancelOrderParams{Reason: &in.Reason, ID: id}); err != nil {
			return err
		}
		return record(ctx, q, p.UserID, c, "order.cancel", "club_order", id, o.FacilityName, map[string]any{"reason": in.Reason})
	})
}
