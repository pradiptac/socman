package community

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/manners"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// A neighbour who sells food or crafts can have one small shop. Others order there, and the two of them settle the
// payment. The office can remove a shop, but it does not see who orders what. See ADR-0077.

const (
	shopClosed  = "closed"
	subjectShop = "shop"
	mostItems   = 50
)

var errShopsOff = apperr.Conflict("SHOPS_OFF", "This society has turned small shops off.")

type ShopListItem struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	About       string    `json:"about"`
	Owner       string    `json:"owner"`
	Mine        bool      `json:"mine"`
	TakesOrders bool      `json:"takes_orders"`
	// Status is open, removed or closed, or unseen: shops are off, or the owner no longer lives here.
	Status string `json:"status"`
	// Items counts what can be ordered now.
	Items int64 `json:"items"`
	// PhotoItemID is an item with a photo, to show in the list.
	PhotoItemID *uuid.UUID `json:"photo_item_id"`
	// Reports counts reports that the office has not looked at. It is null for everyone but the office.
	Reports *int64 `json:"reports"`
}

type Shops struct {
	Items []ShopListItem `json:"items"`
	// CanOpen is true for somebody who can have a shop and has none.
	CanOpen bool `json:"can_open"`
}

func shopStatus(x dbgen.CommunityShop, shown bool) string {
	if x.Status == open && !shown {
		return "unseen"
	}
	return x.Status
}

func (s *Service) Shops(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out Shops, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.AdvertView, func(q *dbgen.Queries, society dbgen.PlatformSociety) error {
		oversees := moderates(p, society)
		rows, err := q.ListShops(ctx, dbgen.ListShopsParams{SocietyID: societyID, ReaderID: p.UserID, Moderates: oversees})
		if err != nil {
			return err
		}
		has := false
		out.Items = httpx.Convert(rows, func(r dbgen.ListShopsRow) ShopListItem {
			x := r.CommunityShop
			item := ShopListItem{
				ID: x.ID, Name: x.Name, About: x.About, Owner: r.OwnerName, Mine: x.OwnerID == p.UserID, TakesOrders: x.TakesOrders, Status: shopStatus(x, r.Shown), Items: r.Items,
			}
			has = has || item.Mine
			if len(r.Photos) > 0 {
				item.PhotoItemID = &r.Photos[0]
			}
			if oversees && !item.Mine {
				item.Reports = &r.Reports
			}
			return item
		})
		set, err := settings(ctx, q, societyID)
		if err != nil || has || !*set.ShopsOn || !p.Holds(authorization.AdvertCreate, at(society.TenantID, societyID)) {
			return err
		}
		_, err = q.FirstUnitOf(ctx, dbgen.FirstUnitOfParams{SocietyID: societyID, UserID: p.UserID})
		if database.IsNoRows(err) {
			return nil
		}
		out.CanOpen = err == nil
		return err
	})
	return out, err
}

type ShopItem struct {
	ID uuid.UUID `json:"id"`
	ShopItemDetails
	HasPhoto bool `json:"has_photo"`
}

type Home struct {
	ID   uuid.UUID `json:"id"`
	Code string    `json:"code"`
}

type Shop struct {
	ShopListItem
	Currency      string       `json:"currency"`
	Terms         *string      `json:"terms"`
	RemovedReason *string      `json:"removed_reason"`
	Version       int32        `json:"version"`
	Goods         []ShopItem   `json:"goods"`
	Homes         []Home       `json:"homes"`
	ReportList    []ShopReport `json:"report_list"`
	// Reported is true if the reader has reported it and the office has not looked yet.
	Reported bool `json:"reported"`
	// Can lists what the reader may do now: edit, close, order, block, report, remove, keep.
	Can []string `json:"can"`
}

type ShopReport struct {
	Reason    string    `json:"reason"`
	Words     *string   `json:"words"`
	CreatedAt time.Time `json:"created_at"`
	Name      string    `json:"name"`
	// Decided is true once the office has looked at it.
	Decided bool `json:"decided"`
}

type shop struct {
	dbgen.GetShopRow
	mine, oversees bool
}

func (x shop) at() authorization.Resource {
	return at(x.CommunityShop.TenantID, x.CommunityShop.SocietyID)
}

// loadShop hides a shop from everyone but its owner and the office unless neighbours can see it.
func loadShop(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (x shop, err error) {
	missing := apperr.NotFound("shop")
	x.GetShopRow, err = q.GetShop(ctx, dbgen.GetShopParams{ReaderID: p.UserID, ID: id})
	if database.IsNoRows(err) || err == nil && (elsewhere(p, x.CommunityShop.SocietyID) || x.CommunityShop.Status == shopClosed) {
		return x, missing
	}
	if err != nil {
		return x, err
	}
	if err := p.Require(authorization.AdvertView, x.at()); err != nil {
		return x, err
	}
	x.mine, x.oversees = x.CommunityShop.OwnerID == p.UserID, p.HoldsToRead(authorization.AdvertModerate, x.at())
	if (!x.Shown || x.Apart) && !x.mine && !x.oversees {
		return x, missing
	}
	return x, nil
}

// changeShop runs fn for a locked shop.
func (s *Service) changeShop(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, shop) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := loadShop(ctx, q, p, id); err != nil {
			return err
		}
		if err := q.LockShop(ctx, id); err != nil {
			return err
		}
		// Again, as somebody else may have changed it.
		x, err := loadShop(ctx, q, p, id)
		if err != nil {
			return err
		}
		return fn(q, x)
	})
}

// editable says whether the reader may change a shop now.
func (x shop) editable(p *authorization.Principal) error {
	if !x.mine || !p.Holds(authorization.AdvertCreate, x.at()) {
		return apperr.Forbidden(authorization.AdvertCreate)
	}
	if x.CommunityShop.Status != open {
		return errShopNotNow
	}
	return nil
}

var errShopNotNow = apperr.Conflict("INVALID_TRANSITION", "The office removed this shop, so this is not possible now.")

func (s *Service) Shop(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Shop, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := loadShop(ctx, q, p, id)
		if err != nil {
			return err
		}
		x := r.CommunityShop
		out = Shop{
			ShopListItem: ShopListItem{ID: x.ID, Name: x.Name, About: x.About, Owner: r.OwnerName, Mine: r.mine, TakesOrders: x.TakesOrders, Status: shopStatus(x, r.Shown)},
			Currency:     r.Currency, Terms: x.Terms, RemovedReason: x.RemovedReason, Version: x.Version, Homes: []Home{}, ReportList: []ShopReport{}, Can: []string{},
		}
		goods, err := q.ListShopItems(ctx, id)
		if err != nil {
			return err
		}
		out.Goods = httpx.Convert(goods, func(g dbgen.ListShopItemsRow) ShopItem {
			if g.Available {
				out.Items++
			}
			if g.PhotoFileID != nil && out.PhotoItemID == nil {
				out.PhotoItemID = &g.ID
			}
			return ShopItem{g.ID, ShopItemDetails{g.Name, g.About, g.PriceMinor, g.Unit, g.Available}, g.PhotoFileID != nil}
		})
		if out.Reported, err = q.HasReportedShop(ctx, dbgen.HasReportedShopParams{ShopID: id, UserID: p.UserID}); err != nil {
			return err
		}
		waiting := int64(0)
		// An owner who also works in the office does not learn who reported them.
		if r.oversees && !r.mine {
			rows, err := q.ListShopReports(ctx, id)
			if err != nil {
				return err
			}
			out.ReportList = httpx.Convert(rows, func(y dbgen.ListShopReportsRow) ShopReport {
				if !y.Decided {
					waiting++
				}
				return ShopReport{y.Reason, y.Words, y.CreatedAt, y.DisplayName, y.Decided}
			})
			out.Reports = &waiting
		}
		creates, decides := p.Holds(authorization.AdvertCreate, r.at()), p.Holds(authorization.AdvertModerate, r.at())
		switch {
		case r.mine && creates && x.Status == open:
			out.Can = append(out.Can, "edit", "close")
		case !r.mine && creates && r.Shown && !r.Apart:
			homes, err := q.ListUnitsOfPerson(ctx, dbgen.ListUnitsOfPersonParams{SocietyID: x.SocietyID, UserID: p.UserID})
			if err != nil {
				return err
			}
			out.Homes = httpx.Convert(homes, func(h dbgen.ListUnitsOfPersonRow) Home { return Home{h.UnitID, h.Code} })
			if x.TakesOrders && out.Items > 0 && len(homes) > 0 {
				out.Can = append(out.Can, "order")
			}
			out.Can = append(out.Can, "block")
			if !out.Reported {
				out.Can = append(out.Can, "report")
			}
		}
		if decides && !r.mine {
			if x.Status == open {
				out.Can = append(out.Can, "remove")
			}
			if x.Status == removed || waiting > 0 {
				out.Can = append(out.Can, "keep")
			}
		}
		return notification.Seen(ctx, q, p.UserID, subjectShop, id)
	})
	return out, err
}

type ShopDetails struct {
	Name  string `json:"name"`
	About string `json:"about"`
	// Terms say how people pay and get what they ordered.
	Terms *string `json:"terms"`
}

func (in *ShopDetails) check(ctx context.Context, q *dbgen.Queries, societyID, owner uuid.UUID) error {
	in.Name, in.About, in.Terms = strings.TrimSpace(in.Name), strings.TrimSpace(in.About), validate.Clean(in.Terms)
	var v validate.Validator
	v.Text("name", in.Name, 80)
	v.Text("about", in.About, 2000)
	v.Optional("terms", in.Terms, 1000)
	if err := v.Err(); err != nil {
		return err
	}
	return manners.Check(ctx, q, societyID, owner, manners.Text{Field: "name", Words: in.Name}, manners.Text{Field: "about", Words: in.About}, manners.Text{Field: "terms", Words: text(in.Terms)})
}

func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (s *Service) OpenShop(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in ShopDetails) (id uuid.UUID, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.AdvertCreate, func(q *dbgen.Queries, society dbgen.PlatformSociety) error {
		if set, err := settings(ctx, q, societyID); err != nil {
			return err
		} else if !*set.ShopsOn {
			return errShopsOff
		}
		if err := in.check(ctx, q, societyID, p.UserID); err != nil {
			return err
		}
		if _, err := q.FirstUnitOf(ctx, dbgen.FirstUnitOfParams{SocietyID: societyID, UserID: p.UserID}); database.IsNoRows(err) {
			return apperr.Conflict("NOT_A_RESIDENT", "Only people who own or live in a unit here can do this.")
		} else if err != nil {
			return err
		}
		id, err = q.AddShop(ctx, dbgen.AddShopParams{TenantID: society.TenantID, SocietyID: societyID, OwnerID: p.UserID, Name: in.Name, About: in.About, Terms: in.Terms})
		if database.Violated(err) == "shops_one_each" {
			return apperr.Conflict("HAS_A_SHOP", "You already have a shop here.")
		}
		if err != nil {
			return err
		}
		return record(ctx, q, &p.UserID, society.TenantID, societyID, "shop.open", "shop", id, in.Name, nil)
	})
	return id, err
}

func noteShop(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, x dbgen.CommunityShop, action string, meta map[string]any) error {
	return record(ctx, q, &p.UserID, x.TenantID, x.SocietyID, "shop."+action, "shop", x.ID, x.Name, meta)
}

type ShopChange struct {
	ShopDetails
	TakesOrders bool  `json:"takes_orders"`
	Version     int32 `json:"version"`
}

func (s *Service) UpdateShop(ctx context.Context, p *authorization.Principal, id uuid.UUID, in ShopChange) error {
	return s.changeShop(ctx, p, id, func(q *dbgen.Queries, x shop) error {
		if err := x.editable(p); err != nil {
			return err
		}
		if err := in.check(ctx, q, x.CommunityShop.SocietyID, p.UserID); err != nil {
			return err
		}
		if err := accounting.One(q.UpdateShop(ctx, dbgen.UpdateShopParams{
			Name: in.Name, About: in.About, Terms: in.Terms, TakesOrders: in.TakesOrders, ID: id, Version: in.Version,
		})); err != nil {
			return err
		}
		return noteShop(ctx, q, p, x.CommunityShop, "update", map[string]any{"takes_orders": in.TakesOrders})
	})
}

// stopOrders turns down what is still open at a shop that is gone.
func stopOrders(ctx context.Context, q *dbgen.Queries, x dbgen.CommunityShop, reason, title string) error {
	rows, err := q.StopShopOrders(ctx, dbgen.StopShopOrdersParams{Reason: &reason, ShopID: x.ID})
	if err != nil {
		return err
	}
	for _, o := range rows {
		if err := tellOne(ctx, q, x, o.BuyerID, o.ID, title+x.Name); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) CloseShop(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeShop(ctx, p, id, func(q *dbgen.Queries, x shop) error {
		if err := x.editable(p); err != nil {
			return err
		}
		if err := q.SetShopStatus(ctx, dbgen.SetShopStatusParams{Status: shopClosed, ID: id}); err != nil {
			return err
		}
		if err := stopOrders(ctx, q, x.CommunityShop, "The shop has closed.", "Your order was stopped, because the shop has closed: "); err != nil {
			return err
		}
		return noteShop(ctx, q, p, x.CommunityShop, "close", nil)
	})
}

func (s *Service) ReportShop(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewReport) error {
	in.Words = validate.Clean(in.Words)
	return s.changeShop(ctx, p, id, func(q *dbgen.Queries, r shop) error {
		x := r.CommunityShop
		if err := p.Require(authorization.AdvertCreate, r.at()); err != nil {
			return err
		}
		if r.mine {
			return apperr.Conflict("OWN_SHOP", "This is your own shop.")
		}
		if err := in.check(); err != nil {
			return err
		}
		n, err := q.ReportShop(ctx, dbgen.ReportShopParams{TenantID: x.TenantID, SocietyID: x.SocietyID, ShopID: id, UserID: p.UserID, Reason: in.Reason, Words: in.Words})
		if err != nil || n == 0 {
			return err
		}
		if err := notification.Announce(ctx, q, x.TenantID, notification.Announcement{
			SocietyID: x.SocietyID, Topic: notification.Neighbours, Permission: authorization.AdvertModerate, Path: "/shops/" + id.String(), SubjectType: subjectShop, SubjectID: id,
			Title: "Someone reported a shop: " + x.Name, Except: x.OwnerID,
		}); err != nil {
			return err
		}
		return noteShop(ctx, q, p, x, "report", map[string]any{"reason": in.Reason})
	})
}

// decideShop is for the office. Nobody decides about their own shop.
func (s *Service) decideShop(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, dbgen.CommunityShop) error) error {
	return s.changeShop(ctx, p, id, func(q *dbgen.Queries, x shop) error {
		if err := p.Require(authorization.AdvertModerate, x.at()); err != nil {
			return err
		}
		if x.mine {
			return apperr.Conflict("OWN_SHOP", "This is your own shop, so somebody else of the office decides.")
		}
		if err := fn(q, x.CommunityShop); err != nil {
			return err
		}
		return q.DecideShopReports(ctx, id)
	})
}

func tellOwner(ctx context.Context, q *dbgen.Queries, x dbgen.CommunityShop, title string) error {
	return notification.Announce(ctx, q, x.TenantID, notification.Announcement{
		SocietyID: x.SocietyID, Topic: notification.Neighbours, UserID: &x.OwnerID, Path: "/shops/" + x.ID.String(), SubjectType: subjectShop, SubjectID: x.ID, Title: title + x.Name,
	})
}

// RemoveShop takes a shop away from everyone, and stops its open orders.
func (s *Service) RemoveShop(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Removal) error {
	in.Reason = strings.TrimSpace(in.Reason)
	return s.decideShop(ctx, p, id, func(q *dbgen.Queries, x dbgen.CommunityShop) error {
		var v validate.Validator
		v.Text("reason", in.Reason, 500)
		if err := v.Err(); err != nil {
			return err
		}
		if x.Status != open {
			return apperr.Conflict("INVALID_TRANSITION", "This shop is removed already.")
		}
		if err := q.SetShopStatus(ctx, dbgen.SetShopStatusParams{Status: removed, Reason: &in.Reason, ID: id}); err != nil {
			return err
		}
		if err := stopOrders(ctx, q, x, "The office removed the shop.", "Your order was stopped, because the office removed the shop: "); err != nil {
			return err
		}
		if err := tellOwner(ctx, q, x, "The office removed your shop: "); err != nil {
			return err
		}
		return noteShop(ctx, q, p, x, "remove", map[string]any{"reason": in.Reason})
	})
}

// KeepShop says that nothing is wrong, and shows a removed shop again.
func (s *Service) KeepShop(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.decideShop(ctx, p, id, func(q *dbgen.Queries, x dbgen.CommunityShop) error {
		if x.Status == removed {
			if err := q.SetShopStatus(ctx, dbgen.SetShopStatusParams{Status: open, ID: id}); err != nil {
				return err
			}
			if err := tellOwner(ctx, q, x, "Your shop can be seen again: "); err != nil {
				return err
			}
		}
		return noteShop(ctx, q, p, x, "keep", map[string]any{"from": x.Status})
	})
}

type ShopItemDetails struct {
	Name       string  `json:"name"`
	About      *string `json:"about"`
	PriceMinor int64   `json:"price_minor"`
	// Unit is what the price is for, such as "box of 6".
	Unit      string `json:"unit"`
	Available bool   `json:"available"`
}

func (in *ShopItemDetails) check(ctx context.Context, q *dbgen.Queries, societyID, owner uuid.UUID) error {
	in.Name, in.Unit, in.About = strings.TrimSpace(in.Name), strings.TrimSpace(in.Unit), validate.Clean(in.About)
	var v validate.Validator
	v.Text("name", in.Name, 80)
	v.Optional("about", in.About, 500)
	v.Text("unit", in.Unit, 40)
	v.Check(in.PriceMinor >= 0 && in.PriceMinor <= accounting.MaxAmount/100_000, "price_minor", "Enter an amount of zero or more.")
	if err := v.Err(); err != nil {
		return err
	}
	return manners.Check(ctx, q, societyID, owner, manners.Text{Field: "name", Words: in.Name}, manners.Text{Field: "about", Words: text(in.About)}, manners.Text{Field: "unit", Words: in.Unit})
}

func (s *Service) AddShopItem(ctx context.Context, p *authorization.Principal, shopID uuid.UUID, in ShopItemDetails) (id uuid.UUID, err error) {
	err = s.changeShop(ctx, p, shopID, func(q *dbgen.Queries, r shop) error {
		if err := r.editable(p); err != nil {
			return err
		}
		x := r.CommunityShop
		if err := in.check(ctx, q, x.SocietyID, p.UserID); err != nil {
			return err
		}
		if there, err := q.ListShopItems(ctx, shopID); err != nil {
			return err
		} else if len(there) >= mostItems {
			return apperr.Conflict("TOO_MANY", "A shop can have at most 50 things. Remove one of them first.")
		}
		if id, err = q.AddShopItem(ctx, dbgen.AddShopItemParams{
			TenantID: x.TenantID, SocietyID: x.SocietyID, ShopID: shopID, Name: in.Name, About: in.About, PriceMinor: in.PriceMinor, Unit: in.Unit, Available: in.Available,
		}); err != nil {
			return err
		}
		return noteShop(ctx, q, p, x, "item.add", map[string]any{"item": in.Name})
	})
	return id, err
}

// ownItem loads something that the reader sells.
func ownItem(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (dbgen.CommunityShopItem, shop, error) {
	i, x, err := seenItem(ctx, q, p, id)
	if err != nil {
		return i, x, err
	}
	return i, x, x.editable(p)
}

func seenItem(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (i dbgen.CommunityShopItem, x shop, err error) {
	if i, err = q.GetShopItem(ctx, id); database.IsNoRows(err) {
		return i, x, apperr.NotFound("item")
	}
	if err != nil {
		return i, x, err
	}
	if x, err = loadShop(ctx, q, p, i.ShopID); err != nil {
		err = hideItem(err)
	}
	return i, x, err
}

func hideItem(err error) error {
	if apperr.Refused(err) {
		return apperr.NotFound("item")
	}
	return err
}

func (s *Service) changeItem(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, dbgen.CommunityShopItem, dbgen.CommunityShop) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		i, x, err := ownItem(ctx, q, p, id)
		if err != nil {
			return err
		}
		if err := q.LockShop(ctx, i.ShopID); err != nil {
			return err
		}
		return fn(q, i, x.CommunityShop)
	})
}

func (s *Service) UpdateShopItem(ctx context.Context, p *authorization.Principal, id uuid.UUID, in ShopItemDetails) error {
	return s.changeItem(ctx, p, id, func(q *dbgen.Queries, _ dbgen.CommunityShopItem, x dbgen.CommunityShop) error {
		if err := in.check(ctx, q, x.SocietyID, p.UserID); err != nil {
			return err
		}
		if err := q.UpdateShopItem(ctx, dbgen.UpdateShopItemParams{Name: in.Name, About: in.About, PriceMinor: in.PriceMinor, Unit: in.Unit, Available: in.Available, ID: id}); err != nil {
			return err
		}
		return noteShop(ctx, q, p, x, "item.update", map[string]any{"item": in.Name, "price_minor": in.PriceMinor, "available": in.Available})
	})
}

func (s *Service) RemoveShopItem(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeItem(ctx, p, id, func(q *dbgen.Queries, i dbgen.CommunityShopItem, x dbgen.CommunityShop) error {
		if err := q.RemoveShopItem(ctx, id); err != nil {
			return err
		}
		return noteShop(ctx, q, p, x, "item.remove", map[string]any{"item": i.Name})
	})
}

func (s *Service) addShopItemPhoto(rec endpoint.Record) httpx.HandlerFunc {
	return s.shelf.AttachPhoto(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (uuid.UUID, error) {
		i, _, err := ownItem(ctx, q, p, id)
		return i.SocietyID, err
	}, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id, fileID uuid.UUID) error {
		i, x, err := ownItem(ctx, q, p, id)
		if err != nil {
			return err
		}
		if err := q.SetShopItemPhoto(ctx, dbgen.SetShopItemPhotoParams{PhotoFileID: &fileID, ID: id}); err != nil {
			return err
		}
		return noteShop(ctx, q, p, x.CommunityShop, "item.photo", map[string]any{"item": i.Name, "file_id": fileID})
	})
}

func (s *Service) getShopItemPhoto(rec endpoint.Record) httpx.HandlerFunc {
	return s.shelf.Fetch(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (*uuid.UUID, error) {
		i, _, err := seenItem(ctx, q, p, id)
		return i.PhotoFileID, err
	})
}
