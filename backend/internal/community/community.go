// Package community is what neighbours do for each other: adverts with conversations about them, small shops, and pets.
// See ADR-0057 and ADR-0077.
package community

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

type Service struct {
	db    *database.DB
	shelf document.Shelf
	box   *secure.Box
}

func NewService(db *database.DB, files document.Store, box *secure.Box) *Service {
	return &Service{db, document.NewShelf(db, files), box}
}

func (s *Service) Routes() []httpx.Route {
	society := endpoint.Record{Param: "societyId", What: "society"}
	unit := endpoint.Record{Param: "unitId", What: "unit"}
	pet := endpoint.Record{Param: "petId", What: "pet"}
	advert := endpoint.Record{Param: "advertId", What: "advert"}
	photo := endpoint.Record{Param: "advertPhotoId", What: "photo"}
	talk := endpoint.Record{Param: "advertTalkId", What: "conversation"}
	blocked := endpoint.Record{Param: "blockedPersonId", What: "blocked person"}
	shop := endpoint.Record{Param: "shopId", What: "shop"}
	shopItem := endpoint.Record{Param: "shopItemId", What: "item"}
	order := endpoint.Record{Param: "shopOrderId", What: "order"}
	report := endpoint.Record{Param: "reportedPostId", What: "report"}
	route := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	view, create, moderate := authorization.AdvertView, authorization.AdvertCreate, authorization.AdvertModerate
	return []httpx.Route{
		route("GET", "/societies/{societyId}/pets", authorization.PetView, endpoint.Get(society, s.Pets)),
		route("POST", "/units/{unitId}/pets", authorization.PetManage, endpoint.CreateOnce(unit, s.AddPet)),
		route("PATCH", "/pets/{petId}", authorization.PetManage, endpoint.Act(pet, s.UpdatePet)),
		route("DELETE", "/pets/{petId}", authorization.PetManage, endpoint.Do(pet, s.RemovePet)),
		route("PUT", "/pets/{petId}/photo", authorization.PetManage, s.addPetPhoto(pet)),
		route("GET", "/pets/{petId}/photo", authorization.PetView, s.getPetPhoto(pet)),

		route("GET", "/societies/{societyId}/community-settings", view, endpoint.Get(society, s.Settings)),
		route("PUT", "/societies/{societyId}/community-settings", moderate, endpoint.Act(society, s.SetSettings)),
		route("GET", "/societies/{societyId}/adverts", view, s.getAdverts(society)),
		route("POST", "/societies/{societyId}/adverts", view, endpoint.CreateOnce(society, s.AddAdvert)),
		route("GET", "/adverts/{advertId}", view, endpoint.Get(advert, s.Advert)),
		// Residents write by one permission and the office by another, which the service checks.
		route("PATCH", "/adverts/{advertId}", view, endpoint.Act(advert, s.UpdateAdvert)),
		route("POST", "/adverts/{advertId}/end", view, endpoint.Do(advert, s.EndAdvert)),
		route("POST", "/adverts/{advertId}/renew", view, endpoint.Do(advert, s.RenewAdvert)),
		route("POST", "/adverts/{advertId}/photos", view, s.addAdvertPhoto(advert)),
		route("GET", "/advert-photos/{advertPhotoId}", view, s.getAdvertPhoto(photo)),
		route("DELETE", "/advert-photos/{advertPhotoId}", view, endpoint.Do(photo, s.DropAdvertPhoto)),
		route("POST", "/adverts/{advertId}/report", create, endpoint.Act(advert, s.ReportAdvert)),
		route("POST", "/adverts/{advertId}/remove", moderate, endpoint.Act(advert, s.RemoveAdvert)),
		route("POST", "/adverts/{advertId}/keep", moderate, endpoint.Do(advert, s.KeepAdvert)),

		route("POST", "/adverts/{advertId}/messages", create, endpoint.Create(advert, s.AnswerAdvert)),
		route("GET", "/advert-talks/{advertTalkId}", view, endpoint.Get(talk, s.Talk)),
		route("POST", "/advert-talks/{advertTalkId}/messages", create, endpoint.Act(talk, s.Write)),
		route("POST", "/advert-talks/{advertTalkId}/stop", create, endpoint.Do(talk, s.StopTalk)),

		route("GET", "/societies/{societyId}/house-rules", view, endpoint.Get(society, s.HouseRules)),
		route("POST", "/societies/{societyId}/house-rules/accept", create, endpoint.Act(society, s.AcceptRules)),
		route("GET", "/societies/{societyId}/blocked-people", view, endpoint.Get(society, s.BlockedPeople)),
		route("POST", "/societies/{societyId}/blocked-people", create, endpoint.Act(society, s.Block)),
		route("DELETE", "/blocked-people/{blockedPersonId}", create, endpoint.Do(blocked, s.Unblock)),
		route("POST", "/societies/{societyId}/reported-posts", create, endpoint.Act(society, s.Report)),
		route("GET", "/societies/{societyId}/reported-posts", moderate, s.getReports(society)),
		route("GET", "/reported-posts/{reportedPostId}", moderate, endpoint.Get(report, s.PostReport)),
		route("POST", "/reported-posts/{reportedPostId}/decide", moderate, endpoint.Act(report, s.DecideReport)),

		route("GET", "/societies/{societyId}/shops", view, endpoint.Get(society, s.Shops)),
		route("POST", "/societies/{societyId}/shops", create, endpoint.Create(society, s.OpenShop)),
		route("GET", "/shops/{shopId}", view, endpoint.Get(shop, s.Shop)),
		route("PATCH", "/shops/{shopId}", create, endpoint.Act(shop, s.UpdateShop)),
		route("POST", "/shops/{shopId}/close", create, endpoint.Do(shop, s.CloseShop)),
		route("POST", "/shops/{shopId}/report", create, endpoint.Act(shop, s.ReportShop)),
		route("POST", "/shops/{shopId}/remove", moderate, endpoint.Act(shop, s.RemoveShop)),
		route("POST", "/shops/{shopId}/keep", moderate, endpoint.Do(shop, s.KeepShop)),
		route("POST", "/shops/{shopId}/items", create, endpoint.Create(shop, s.AddShopItem)),
		route("PATCH", "/shop-items/{shopItemId}", create, endpoint.Act(shopItem, s.UpdateShopItem)),
		route("DELETE", "/shop-items/{shopItemId}", create, endpoint.Do(shopItem, s.RemoveShopItem)),
		route("PUT", "/shop-items/{shopItemId}/photo", create, s.addShopItemPhoto(shopItem)),
		route("GET", "/shop-items/{shopItemId}/photo", view, s.getShopItemPhoto(shopItem)),
		route("POST", "/shops/{shopId}/orders", create, endpoint.CreateOnce(shop, s.Order)),
		route("GET", "/societies/{societyId}/shop-orders", view, s.getShopOrders(society)),
		route("GET", "/shop-orders/{shopOrderId}", view, endpoint.Get(order, s.ShopOrder)),
		route("POST", "/shop-orders/{shopOrderId}/status", create, endpoint.Act(order, s.MoveShopOrder)),
	}
}

// inSociety runs fn once the principal may do something across a society.
func (s *Service) inSociety(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.PlatformSociety) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, id)
		if err != nil {
			return err
		}
		if err := p.Require(permission, tenancy.At(society)); err != nil {
			return err
		}
		return fn(q, society)
	})
}

func at(tenantID, societyID uuid.UUID, owners ...uuid.UUID) authorization.Resource {
	return authorization.Resource{TenantID: tenantID, SocietyID: societyID, Owners: owners}
}

// elsewhere tells whether a record lies in another society than the one the principal works in.
func elsewhere(p *authorization.Principal, societyID uuid.UUID) bool {
	return p.SocietyID != uuid.Nil && p.SocietyID != societyID
}

// hide turns a refusal into "not found" for someone who may not even see the record.
func hide(p *authorization.Principal, err error, view string, r authorization.Resource, what string) error {
	if errors.Is(err, apperr.Forbidden("")) && !p.Holds(view, r) {
		return apperr.NotFound(what)
	}
	return err
}

func record(ctx context.Context, q *dbgen.Queries, by *uuid.UUID, tenantID, societyID uuid.UUID, action, kind string, id uuid.UUID, target string, meta map[string]any) error {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["target"] = target
	return audit.Record(ctx, q, audit.Event{
		TenantID: &tenantID, SocietyID: &societyID, ActorID: by, Action: "community." + action,
		ResourceType: kind, ResourceID: &id, Outcome: audit.Success, Metadata: meta,
	})
}

// midnight is when a day begins at the society.
func midnight(day pgtype.Date, loc *time.Location) time.Time {
	y, m, d := day.Time.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, loc)
}

func today(society dbgen.PlatformSociety) (pgtype.Date, *time.Location, error) {
	loc, err := time.LoadLocation(society.Timezone)
	if err != nil {
		return pgtype.Date{}, nil, err
	}
	return accounting.Day(time.Now().In(loc)), loc, nil
}

func plus(day pgtype.Date, days int) pgtype.Date {
	return pgtype.Date{Time: day.Time.AddDate(0, 0, days), Valid: true}
}

// Settings hold for the adverts of a society.
type Settings struct {
	AdvertsOn bool    `json:"adverts_on"`
	Rules     *string `json:"rules"`
	// OwnWords are those that the society does not allow besides ours. Only the office sees them.
	OwnWords []string `json:"own_words"`
	// ShopsOn lets residents open small shops. Screens from before this existed leave it out.
	ShopsOn *bool `json:"shops_on"`
}

type ShownSettings struct {
	Settings
	// Currency is that of the prices.
	Currency string `json:"currency"`
}

func settings(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID) (Settings, error) {
	x, err := q.GetCommunitySettings(ctx, societyID)
	if database.IsNoRows(err) {
		on := true
		return Settings{AdvertsOn: true, OwnWords: []string{}, ShopsOn: &on}, nil
	}
	return Settings{x.AdvertsOn, x.Rules, x.OwnWords, &x.ShopsOn}, err
}

func (s *Service) Settings(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out ShownSettings, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.AdvertView, func(q *dbgen.Queries, x dbgen.PlatformSociety) error {
		set, err := settings(ctx, q, societyID)
		if !moderates(p, x) {
			set.OwnWords = []string{}
		}
		out = ShownSettings{set, x.Currency}
		return err
	})
	return out, err
}

func (s *Service) SetSettings(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in Settings) error {
	in.Rules = validate.Clean(in.Rules)
	own, err := ownWords(in.OwnWords)
	if err != nil {
		return err
	}
	return s.inSociety(ctx, p, societyID, authorization.AdvertModerate, func(q *dbgen.Queries, x dbgen.PlatformSociety) error {
		var v validate.Validator
		v.Optional("rules", in.Rules, 5000)
		if err := v.Err(); err != nil {
			return err
		}
		before, err := settings(ctx, q, societyID)
		if err != nil {
			return err
		}
		// Screens from before this existed leave it out.
		if in.OwnWords == nil {
			own = before.OwnWords
		}
		if in.ShopsOn == nil {
			in.ShopsOn = before.ShopsOn
		}
		if err := q.SaveCommunitySettings(ctx, dbgen.SaveCommunitySettingsParams{SocietyID: societyID, TenantID: x.TenantID, AdvertsOn: in.AdvertsOn, Rules: in.Rules, OwnWords: own, ShopsOn: *in.ShopsOn}); err != nil {
			return err
		}
		return record(ctx, q, &p.UserID, x.TenantID, societyID, "settings.update", "society", societyID, x.Name, map[string]any{"adverts_on": in.AdvertsOn, "own_words": len(own), "shops_on": *in.ShopsOn})
	})
}
