package identity

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/mail"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
)

// EventAccountDeleted sends the last email. The account no longer has an address, so the event carries it, sealed.
const EventAccountDeleted = "identity.account_deleted"

type goodbye struct {
	Name    string `json:"name"`
	Address []byte `json:"address"`
}

// Hurdle is something that a person has to settle before they can go.
type Hurdle struct {
	// Kind is works_here, on_duty or only_administrator.
	Kind string `json:"kind"`
	// Where names the account that would be left without an administrator.
	Where string `json:"where"`
}

type Deletion struct {
	Hurdles []Hurdle `json:"hurdles"`
}

func hurdles(ctx context.Context, q *dbgen.Queries, userID uuid.UUID) ([]Hurdle, error) {
	out := []Hurdle{}
	works, err := q.WorksForPlatform(ctx, userID)
	if err != nil {
		return nil, err
	}
	if works {
		out = append(out, Hurdle{Kind: "works_here"})
	}
	duty, err := q.IsOnDuty(ctx, userID)
	if err != nil {
		return nil, err
	}
	if duty {
		out = append(out, Hurdle{Kind: "on_duty"})
	}
	accounts, err := q.LockAccountsOf(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, a := range accounts {
		people, err := q.ListAccountPeople(ctx, dbgen.ListAccountPeopleParams{Permission: authorization.SupportAccessDecide, TenantID: &a.ID})
		if err != nil {
			return nil, err
		}
		runs, others := false, false
		for _, x := range people {
			if x.ID == userID {
				runs = true
			} else if x.Status == "active" {
				others = true
			}
		}
		if runs && !others {
			out = append(out, Hurdle{Kind: "only_administrator", Where: a.Name})
		}
	}
	return out, nil
}

// Deletion says whether the person can delete their account now.
func (s *Service) Deletion(ctx context.Context, p *authorization.Principal) (out Deletion, err error) {
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		out.Hurdles, err = hurdles(ctx, q, p.UserID)
		return err
	})
	return out, err
}

// DeleteAccount ends the login of a person at once and everywhere. What the societies keep about them, such as bills,
// visits and the audit trail, stays with their name. See ADR-0061.
func (s *Service) DeleteAccount(ctx context.Context, p *authorization.Principal, password string) error {
	forget, err := s.confirm(ctx, p, password)
	if err != nil {
		return err
	}
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		if err := forget(ctx, q); err != nil {
			return err
		}
		stops, err := hurdles(ctx, q, p.UserID)
		if err != nil {
			return err
		}
		if len(stops) > 0 {
			return apperr.Conflict("NOT_YET", "Something has to be settled before you can delete your account.")
		}
		user, err := q.GetUser(ctx, p.UserID)
		if err != nil {
			return err
		}
		places, err := q.PlacesOfUser(ctx, p.UserID)
		if err != nil {
			return err
		}
		alone, err := q.GroupsLeftAlone(ctx, p.UserID)
		if err != nil {
			return err
		}
		if err := stopOrders(ctx, q, p.UserID); err != nil {
			return err
		}
		if err := q.EraseFromPlaces(ctx, p.UserID); err != nil {
			return err
		}
		if err := q.EraseSignIn(ctx, p.UserID); err != nil {
			return err
		}
		for _, x := range places {
			if err := left(ctx, q, user, x); err != nil {
				return err
			}
		}
		for _, g := range alone {
			if err := notification.Announce(ctx, q, g.TenantID, notification.Announcement{
				SocietyID: g.SocietyID, Topic: notification.Requests, Permission: authorization.GroupManage, Path: "/groups/" + g.ID.String(),
				SubjectType: "group", SubjectID: g.ID, Title: "Nobody looks after this group any more: " + g.Name,
			}); err != nil {
				return err
			}
		}
		if user.PrimaryEmail != nil {
			if err := outbox.Add(ctx, q, outbox.Event{
				Type: EventAccountDeleted, AggregateType: "user", AggregateID: user.ID,
				Payload: goodbye{user.DisplayName, s.box.Seal([]byte(*user.PrimaryEmail), user.ID[:])},
			}); err != nil {
				return err
			}
		}
		return audit.RecordSecurity(ctx, q, &p.UserID, "account_deleted", audit.Success, nil)
	})
}

// stopOrders ends what was ordered from or by somebody who goes, and tells the other one.
func stopOrders(ctx context.Context, q *dbgen.Queries, userID uuid.UUID) error {
	rows, err := q.StopOrdersOfUser(ctx, userID)
	if err != nil {
		return err
	}
	for _, o := range rows {
		who, title := o.BuyerID, "Your order was stopped, because the shop has closed: "+o.ShopName
		if o.BuyerID == userID {
			who, title = o.OwnerID, fmt.Sprintf("An order of your shop was cancelled: number %d", o.Number)
		}
		if err := notification.Announce(ctx, q, o.TenantID, notification.Announcement{
			SocietyID: o.SocietyID, Topic: notification.Neighbours, UserID: &who, Path: "/shop-orders/" + o.ID.String(), SubjectType: "shop_order", SubjectID: o.ID, Title: title,
		}); err != nil {
			return err
		}
	}
	return nil
}

// left writes it into the audit trail of a place where the person was known, and tells its office.
func left(ctx context.Context, q *dbgen.Queries, user dbgen.IdentityUser, x dbgen.PlacesOfUserRow) error {
	if err := audit.Record(ctx, q, audit.Event{
		TenantID: &x.TenantID, SocietyID: x.SocietyID, ActorID: &user.ID, Action: "identity.account.delete", ResourceType: "user", ResourceID: &user.ID, Outcome: audit.Success,
	}); err != nil || x.SocietyID == nil {
		return err
	}
	a := notification.Announcement{
		SocietyID: *x.SocietyID, Topic: notification.Requests, Permission: authorization.MembershipManage, Path: "/people",
		SubjectType: "user", SubjectID: user.ID, Title: "Deleted their account: " + user.DisplayName,
	}
	if x.ResidentID != uuid.Nil {
		a.Permission, a.Path = authorization.ResidentManage, "/residents/"+x.ResidentID.String()
	}
	return notification.Announce(ctx, q, x.TenantID, a)
}

func (s *Service) sayGoodbye(ctx context.Context, q *dbgen.Queries, sender mail.Sender, e dbgen.IntegrationsOutboxEvent) error {
	var g goodbye
	if err := json.Unmarshal(e.Payload, &g); err != nil {
		return err
	}
	address, err := s.box.Open(g.Address, e.AggregateID[:])
	if err != nil {
		return err
	}
	to := string(address)
	return write(ctx, q, sender, dbgen.IdentityUser{ID: e.AggregateID, DisplayName: g.Name, PrimaryEmail: &to}, "Your CommunityOS account is deleted",
		"You deleted your account. Nobody can sign in with it any more, and it cannot be brought back.",
		"Your society keeps what it has to keep, such as bills and the log of the gate. Its office answers questions about that.",
		"Was it not you? Then call the office of your society at once.")
}

func (s *Service) getDeletion(w http.ResponseWriter, r *http.Request) error {
	out, err := s.Deletion(r.Context(), authorization.FromContext(r.Context()))
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusOK, out)
}

func (s *Service) postDeletion(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[struct {
		Password string `json:"password"`
	}](w, r)
	if err != nil {
		return err
	}
	if err := s.DeleteAccount(r.Context(), authorization.FromContext(r.Context()), in.Password); err != nil {
		return err
	}
	s.setCookies(w, Tokens{})
	w.WriteHeader(http.StatusNoContent)
	return nil
}
