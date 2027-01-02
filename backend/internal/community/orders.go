package community

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/manners"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// The states of an order.
const (
	placed    = "placed"
	accepted  = "accepted"
	ready     = "ready"
	done      = "done"
	declined  = "declined"
	cancelled = "cancelled"

	subjectOrder = "shop_order"
	// mostOrders is how many open orders somebody can have at one shop.
	mostOrders = 5
	// orderAhead is for how many days ahead something can be ordered.
	orderAhead = 90
)

// steps are what the shop can do with an order.
var steps = map[string][]string{
	placed:   {accepted, declined},
	accepted: {ready, done, declined},
	ready:    {done, declined},
}

type Wanted struct {
	ItemID   uuid.UUID `json:"item_id"`
	Quantity int16     `json:"quantity"`
}

type NewOrder struct {
	Items []Wanted `json:"items"`
	// UnitID is where to bring it: one of the buyer's homes.
	UnitID   uuid.UUID   `json:"unit_id"`
	Note     *string     `json:"note"`
	WantedOn pgtype.Date `json:"wanted_on"`
	// TotalMinor is what the buyer was told that it costs.
	TotalMinor int64 `json:"total_minor"`
}

func tellOne(ctx context.Context, q *dbgen.Queries, x dbgen.CommunityShop, who, order uuid.UUID, title string) error {
	return notification.Announce(ctx, q, x.TenantID, notification.Announcement{
		SocietyID: x.SocietyID, Topic: notification.Neighbours, UserID: &who, Path: "/shop-orders/" + order.String(), SubjectType: subjectOrder, SubjectID: order, Title: title,
	})
}

// Order asks a shop for something. The shop still has to accept.
func (s *Service) Order(ctx context.Context, p *authorization.Principal, shopID uuid.UUID, in NewOrder, key string) (id uuid.UUID, err error) {
	in.Note = validate.Clean(in.Note)
	err = s.changeShop(ctx, p, shopID, func(q *dbgen.Queries, x shop) error {
		if err := p.Require(authorization.AdvertCreate, x.at()); err != nil {
			return err
		}
		id, err = idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: "community.shop.order", TenantID: &p.TenantID, ActorID: p.UserID, Input: []any{shopID, in}}, func() (uuid.UUID, error) {
			return order(ctx, q, p, x, in)
		})
		return err
	})
	return id, err
}

func order(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, r shop, in NewOrder) (uuid.UUID, error) {
	x := r.CommunityShop
	if r.mine {
		return uuid.Nil, apperr.Conflict("OWN_SHOP", "This is your own shop.")
	}
	if !r.Shown || r.Apart || !x.TakesOrders {
		return uuid.Nil, apperr.Conflict("NO_ORDERS", "This shop takes no orders now.")
	}
	var v validate.Validator
	v.Check(len(in.Items) > 0 && len(in.Items) <= mostItems, "items", "Choose something to order.")
	v.Optional("note", in.Note, 500)
	v.Check(!in.WantedOn.Valid || !in.WantedOn.Time.Before(r.Today.Time) && !in.WantedOn.Time.After(plus(r.Today, orderAhead).Time), "wanted_on", "Choose a day in the next 90 days.")
	if err := v.Err(); err != nil {
		return uuid.Nil, err
	}
	homes, err := q.ListUnitsOfPerson(ctx, dbgen.ListUnitsOfPersonParams{SocietyID: x.SocietyID, UserID: p.UserID})
	if err != nil {
		return uuid.Nil, err
	}
	home := slices.IndexFunc(homes, func(h dbgen.ListUnitsOfPersonRow) bool { return h.UnitID == in.UnitID })
	if home < 0 {
		return uuid.Nil, apperr.Invalid(apperr.Detail{Field: "unit_id", Message: "Choose a home from the list."})
	}
	if err := manners.Check(ctx, q, x.SocietyID, p.UserID, manners.Text{Field: "note", Words: text(in.Note)}); err != nil {
		return uuid.Nil, err
	}
	if n, err := q.CountOpenOrders(ctx, dbgen.CountOpenOrdersParams{ShopID: x.ID, BuyerID: p.UserID}); err != nil {
		return uuid.Nil, err
	} else if n >= mostOrders {
		return uuid.Nil, apperr.Conflict("TOO_MANY", "You have 5 open orders here already. Wait until the shop has finished one.")
	}
	goods, err := q.ListShopItems(ctx, x.ID)
	if err != nil {
		return uuid.Nil, err
	}
	total, seen := int64(0), map[uuid.UUID]bool{}
	lines := make([]dbgen.AddShopOrderLineParams, 0, len(in.Items))
	for _, w := range in.Items {
		i := slices.IndexFunc(goods, func(g dbgen.ListShopItemsRow) bool { return g.ID == w.ItemID })
		if i < 0 || !goods[i].Available || seen[w.ItemID] {
			return uuid.Nil, apperr.Conflict("NOT_AVAILABLE", "Something that you chose is no longer available. Look at the shop again.")
		}
		if w.Quantity < 1 || w.Quantity > 100 {
			return uuid.Nil, apperr.Invalid(apperr.Detail{Field: "items", Message: "Choose a number from 1 to 100."})
		}
		g := goods[i]
		seen[g.ID] = true
		total += g.PriceMinor * int64(w.Quantity)
		lines = append(lines, dbgen.AddShopOrderLineParams{
			ItemID: g.ID, TenantID: x.TenantID, SocietyID: x.SocietyID, ShopID: x.ID, Name: g.Name, Unit: g.Unit, PriceMinor: g.PriceMinor, Quantity: w.Quantity,
		})
	}
	if total != in.TotalMinor {
		return uuid.Nil, apperr.Conflict("PRICE_CHANGED", "A price has changed. Look at the shop again before you order.")
	}
	o, err := q.AddShopOrder(ctx, dbgen.AddShopOrderParams{
		TenantID: x.TenantID, SocietyID: x.SocietyID, ShopID: x.ID, BuyerID: p.UserID, UnitID: in.UnitID, Note: in.Note, WantedOn: in.WantedOn, TotalMinor: total,
	})
	if err != nil {
		return uuid.Nil, err
	}
	for _, l := range lines {
		l.OrderID = o.ID
		if err := q.AddShopOrderLine(ctx, l); err != nil {
			return uuid.Nil, err
		}
	}
	if err := tellOne(ctx, q, x, x.OwnerID, o.ID, fmt.Sprintf("New order for your shop from %s: number %d", homes[home].Code, o.Number)); err != nil {
		return uuid.Nil, err
	}
	// What somebody buys is nobody's business, so the audit log only has that there is an order.
	return o.ID, record(ctx, q, &p.UserID, x.TenantID, x.SocietyID, "shop_order.place", "shop_order", o.ID, x.Name, nil)
}

type OrderListItem struct {
	ID         uuid.UUID   `json:"id"`
	Number     int32       `json:"number"`
	Status     string      `json:"status"`
	TotalMinor int64       `json:"total_minor"`
	WantedOn   pgtype.Date `json:"wanted_on"`
	CreatedAt  time.Time   `json:"created_at"`
	ShopName   string      `json:"shop_name"`
	BuyerName  string      `json:"buyer_name"`
	UnitCode   string      `json:"unit_code"`
	// What sums it up, such as "2 × Lemon pickle".
	What     string `json:"what"`
	Currency string `json:"currency"`
}

func (s *Service) getShopOrders(rec endpoint.Record) httpx.HandlerFunc {
	return endpointPage(rec, func(r *http.Request, p *authorization.Principal, societyID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[OrderListItem], err error) {
		ctx, query := r.Context(), r.URL.Query()
		list := query.Get("list")
		if list != "" && list != "mine" && list != "shop" {
			return page, apperr.BadRequest("This list is not valid.")
		}
		err = s.inSociety(ctx, p, societyID, authorization.AdvertView, func(q *dbgen.Queries, society dbgen.PlatformSociety) error {
			rows, err := q.ListShopOrders(ctx, dbgen.ListShopOrdersParams{
				SocietyID: societyID, OfShop: list == "shop", ReaderID: p.UserID, OnlyOpen: query.Get("open") == "true", BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
			})
			page = httpx.NewPage(rows, c,
				func(o dbgen.ListShopOrdersRow) (time.Time, uuid.UUID) { return o.CreatedAt, o.ID },
				func(o dbgen.ListShopOrdersRow) OrderListItem {
					return OrderListItem{o.ID, o.Number, o.Status, o.TotalMinor, o.WantedOn, o.CreatedAt, o.ShopName, o.BuyerName, o.UnitCode, o.What, society.Currency}
				})
			return err
		})
		return page, err
	})
}

type OrderLine struct {
	Name       string `json:"name"`
	Unit       string `json:"unit"`
	PriceMinor int64  `json:"price_minor"`
	Quantity   int16  `json:"quantity"`
}

type Order struct {
	OrderListItem
	ShopID    uuid.UUID   `json:"shop_id"`
	OwnerName string      `json:"owner_name"`
	Note      *string     `json:"note"`
	Reason    *string     `json:"reason"`
	ChangedAt time.Time   `json:"changed_at"`
	Lines     []OrderLine `json:"lines"`
	// Sells is true for whoever has the shop.
	Sells bool `json:"sells"`
	// Can lists the states to which the reader can move it, and block.
	Can []string `json:"can"`
}

// loadOrder finds an order for the two people whom it concerns. For everybody else it is not there.
func loadOrder(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (dbgen.GetShopOrderRow, error) {
	r, err := q.GetShopOrder(ctx, id)
	o := r.CommunityShopOrder
	if database.IsNoRows(err) || err == nil && (elsewhere(p, o.SocietyID) || o.BuyerID != p.UserID && r.OwnerID != p.UserID) {
		return r, apperr.NotFound("order")
	}
	if err != nil {
		return r, err
	}
	return r, p.Require(authorization.AdvertView, at(o.TenantID, o.SocietyID))
}

// next lists what the reader can do with an order.
func next(r dbgen.GetShopOrderRow, reader uuid.UUID) []string {
	o := r.CommunityShopOrder
	if r.OwnerID == reader {
		return slices.Clone(steps[o.Status])
	}
	// Nobody waits for a shop that is gone.
	if o.Status == placed || !r.Shown && (o.Status == accepted || o.Status == ready) {
		return []string{cancelled}
	}
	return []string{}
}

func (s *Service) ShopOrder(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Order, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := loadOrder(ctx, q, p, id)
		if err != nil {
			return err
		}
		o := r.CommunityShopOrder
		lines, err := q.ListShopOrderLines(ctx, id)
		if err != nil {
			return err
		}
		out = Order{
			OrderListItem: OrderListItem{o.ID, o.Number, o.Status, o.TotalMinor, o.WantedOn, o.CreatedAt, r.ShopName, r.BuyerName, r.UnitCode, "", r.Currency},
			ShopID:        o.ShopID, OwnerName: r.OwnerName, Note: o.Note, Reason: o.Reason, ChangedAt: o.ChangedAt, Sells: r.OwnerID == p.UserID, Can: []string{},
		}
		for i, l := range lines {
			if i > 0 {
				out.What += ", "
			}
			out.What += fmt.Sprintf("%d × %s", l.Quantity, l.Name)
		}
		out.Lines = httpx.Convert(lines, func(l dbgen.ListShopOrderLinesRow) OrderLine { return OrderLine(l) })
		if p.Holds(authorization.AdvertCreate, at(o.TenantID, o.SocietyID)) {
			out.Can = append(next(r, p.UserID), "block")
		}
		return notification.Seen(ctx, q, p.UserID, subjectOrder, id)
	})
	return out, err
}

type OrderMove struct {
	Status string  `json:"status"`
	Reason *string `json:"reason"`
}

// MoveShopOrder is the next step of an order, by the shop or by the buyer.
func (s *Service) MoveShopOrder(ctx context.Context, p *authorization.Principal, id uuid.UUID, in OrderMove) error {
	in.Reason = validate.Clean(in.Reason)
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := loadOrder(ctx, q, p, id)
		if err != nil {
			return err
		}
		o := r.CommunityShopOrder
		if err := p.Require(authorization.AdvertCreate, at(o.TenantID, o.SocietyID)); err != nil {
			return err
		}
		if r.CommunityShopOrder.Status, err = q.LockShopOrder(ctx, id); err != nil {
			return err
		}
		var v validate.Validator
		v.OneOf("status", in.Status, accepted, ready, done, declined, cancelled)
		v.Optional("reason", in.Reason, 300)
		v.Check(in.Status != declined || in.Reason != nil, "reason", "Say why.")
		if err := v.Err(); err != nil {
			return err
		}
		if !slices.Contains(next(r, p.UserID), in.Status) {
			return apperr.Conflict("INVALID_TRANSITION", "This order has moved on, so this is not possible now. Load it again.")
		}
		if in.Status != declined {
			in.Reason = nil
		} else if err := manners.Check(ctx, q, o.SocietyID, p.UserID, manners.Text{Field: "reason", Words: *in.Reason}); err != nil {
			return err
		}
		if err := q.MoveShopOrder(ctx, dbgen.MoveShopOrderParams{Status: in.Status, Reason: in.Reason, ID: id}); err != nil {
			return err
		}
		x := dbgen.CommunityShop{ID: o.ShopID, TenantID: o.TenantID, SocietyID: o.SocietyID}
		who, title := o.BuyerID, map[string]string{
			accepted: "Your order was accepted: " + r.ShopName, ready: "Your order is ready: " + r.ShopName,
			declined: "Your order was not accepted: " + r.ShopName, done: "Your order is finished: " + r.ShopName,
		}[in.Status]
		if in.Status == cancelled {
			who, title = r.OwnerID, fmt.Sprintf("An order of your shop was cancelled: number %d", o.Number)
		}
		if err := tellOne(ctx, q, x, who, id, title); err != nil {
			return err
		}
		return record(ctx, q, &p.UserID, o.TenantID, o.SocietyID, "shop_order."+in.Status, "shop_order", id, r.ShopName, nil)
	})
}
