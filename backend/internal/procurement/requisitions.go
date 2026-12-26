package procurement

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

type RequisitionListItem struct {
	ID            uuid.UUID   `json:"id"`
	Number        int32       `json:"number"`
	Title         string      `json:"title"`
	NeededBy      pgtype.Date `json:"needed_by"`
	EstimateMinor int64       `json:"estimate_minor"`
	Status        string      `json:"status"`
	CreatedAt     time.Time   `json:"created_at"`
	CreatedBy     *string     `json:"created_by"`
	OrderID       *uuid.UUID  `json:"order_id"`
	OrderStatus   *string     `json:"order_status"`
	// Quotations is "open" or "closed" once vendors were asked.
	Quotations *string `json:"quotations"`
}

// mineOnly is the reader's login if they only see what they asked for themselves.
func mineOnly(p *authorization.Principal, b dbgen.FinanceBook, permission string) *uuid.UUID {
	if p.Holds(permission, accounting.At(b)) {
		return nil
	}
	return &p.UserID
}

func (s *Service) getRequisitions(rec endpoint.Record) httpx.HandlerFunc {
	return paged(rec, func(ctx context.Context, p *authorization.Principal, id uuid.UUID, r *http.Request, c httpx.Cursor) (page httpx.PageOf[RequisitionListItem], err error) {
		d := deed{may: authorization.RequisitionView, view: authorization.RequisitionView, owners: []uuid.UUID{p.UserID}}
		err = s.inBook(ctx, p, id, d, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
			rows, err := q.ListRequisitions(ctx, dbgen.ListRequisitionsParams{
				BookID: id, CreatedBy: mineOnly(p, b, authorization.RequisitionView), OpenOnly: r.URL.Query().Get("open") == "true",
				BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
			})
			page = httpx.NewPage(rows, c,
				func(r dbgen.ListRequisitionsRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
				func(r dbgen.ListRequisitionsRow) RequisitionListItem {
					return RequisitionListItem{r.ID, r.Number, r.Title, r.NeededBy, r.EstimateMinor, r.Status, r.CreatedAt, r.CreatedByName, r.OrderID, r.OrderStatus, r.RequestStatus}
				})
			return err
		})
		return page, err
	})
}

type NewRequisitionItem struct {
	Description string  `json:"description"`
	Unit        string  `json:"unit"`
	Quantity    float64 `json:"quantity"`
	// EstimateMinor is what the whole line may cost.
	EstimateMinor int64      `json:"estimate_minor"`
	PartID        *uuid.UUID `json:"part_id"`
}

type NewRequisition struct {
	Title     string               `json:"title"`
	Reason    string               `json:"reason"`
	NeededBy  pgtype.Date          `json:"needed_by"`
	AccountID *uuid.UUID           `json:"account_id"`
	TicketID  *uuid.UUID           `json:"ticket_id"`
	Items     []NewRequisitionItem `json:"items"`
}

const maxItems = 50

func checkQuantity(v *validate.Validator, field string, quantity float64) {
	v.Check(quantity > 0 && quantity <= maxQuantity, field, "Enter more than zero and at most 1,000,000.")
	v.Check(math.Abs(quantity*1000-math.Round(quantity*1000)) < 1e-6, field, "Enter at most three digits after the point.")
}

func requestPath(id uuid.UUID) string { return "/purchasing/requests/" + id.String() }

func requestName(r dbgen.ProcurementPurchaseRequisition) string {
	return fmt.Sprintf("Request %d: %s", r.Number, r.Title)
}

func (s *Service) AddRequisition(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in NewRequisition, key string) (id uuid.UUID, err error) {
	d := deed{may: authorization.RequisitionCreate, view: authorization.RequisitionView, lock: true, owners: []uuid.UUID{p.UserID}}
	err = s.inBook(ctx, p, bookID, d, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		id, err = accounting.Once(ctx, q, p, "procurement.requisition.create", key, in, func() (uuid.UUID, error) { return addRequisition(ctx, q, p, b, in) })
		return err
	})
	return id, err
}

func addRequisition(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, in NewRequisition) (id uuid.UUID, err error) {
	in.Title, in.Reason = strings.TrimSpace(in.Title), strings.TrimSpace(in.Reason)
	var v validate.Validator
	v.Text("title", in.Title, 160)
	v.Text("reason", in.Reason, 2000)
	if in.NeededBy.Valid {
		v.Date("needed_by", in.NeededBy)
	}
	v.Check(len(in.Items) > 0, "items", "Add at least one thing to buy.")
	v.Check(len(in.Items) <= maxItems, "items", "Add at most 50 things. Make another request for the rest.")
	var total int64
	for i := range in.Items {
		item, at := &in.Items[i], fmt.Sprintf("items.%d.", i)
		item.Description, item.Unit = strings.TrimSpace(item.Description), strings.TrimSpace(item.Unit)
		v.Text(at+"description", item.Description, 200)
		v.Text(at+"unit", item.Unit, 20)
		checkQuantity(&v, at+"quantity", item.Quantity)
		checkMoney(&v, at+"estimate_minor", item.EstimateMinor)
		total = sum(total, item.EstimateMinor)
	}
	v.Check(total <= accounting.MaxAmount, "items", "This is too much in all.")
	if err := v.Err(); err != nil {
		return id, err
	}
	if in.AccountID != nil {
		if err := spendingAccount(ctx, q, b, *in.AccountID); err != nil {
			return id, err
		}
	}
	if in.TicketID != nil {
		// The society's maintenance has nothing to do with the book of a club.
		t, err := q.GetTicket(ctx, *in.TicketID)
		if database.IsNoRows(err) || err == nil && (t.SocietyID != b.SocietyID || b.ClubID != nil || !p.Holds(authorization.TicketView, accounting.At(b))) {
			return id, accounting.Field("ticket_id", "Choose a maintenance request from the list.")
		}
		if err != nil {
			return id, err
		}
	}
	for i, item := range in.Items {
		if item.PartID == nil {
			continue
		}
		part, err := q.LockSparePart(ctx, *item.PartID)
		if database.IsNoRows(err) || err == nil && (part.SocietyID != b.SocietyID || deref(part.ClubID) != deref(b.ClubID) || part.Status != active) {
			return id, accounting.Field(fmt.Sprintf("items.%d.part_id", i), "Choose something from the store.")
		}
		if err != nil {
			return id, err
		}
		in.Items[i].Unit = part.Unit // What is delivered is added to the store, so both count alike.
	}
	number, err := accounting.Number(ctx, q, b, "requisition", 1)
	if err != nil {
		return id, err
	}
	r, err := q.CreateRequisition(ctx, dbgen.CreateRequisitionParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, Number: number, Title: in.Title, Reason: in.Reason, NeededBy: in.NeededBy,
		AccountID: in.AccountID, TicketID: in.TicketID, EstimateMinor: total, CreatedBy: p.UserID,
	})
	if err != nil {
		return id, err
	}
	for i, item := range in.Items {
		if err := q.AddRequisitionItem(ctx, dbgen.AddRequisitionItemParams{
			TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, RequisitionID: r.ID, Position: int16(i + 1), //nolint:gosec // At most maxItems.
			Description: item.Description, Unit: item.Unit, Quantity: item.Quantity, EstimateMinor: item.EstimateMinor, PartID: item.PartID,
		}); err != nil {
			return id, err
		}
	}
	if err := tell(ctx, q, b, authorization.RequisitionDecide, p.UserID, notification.Announcement{
		Title: "Somebody asks to buy something: " + in.Title, Path: requestPath(r.ID), SubjectType: "requisition", SubjectID: r.ID,
	}); err != nil {
		return id, err
	}
	return r.ID, accounting.Record(ctx, q, p, b, "procurement.requisition.create", "requisition", r.ID, requestName(r), map[string]any{"estimate_minor": total})
}

type RequisitionItem struct {
	ID uuid.UUID `json:"id"`
	NewRequisitionItem
}

type Requisition struct {
	ID            uuid.UUID         `json:"id"`
	BookID        uuid.UUID         `json:"book_id"`
	Currency      string            `json:"currency"`
	Number        int32             `json:"number"`
	Title         string            `json:"title"`
	Reason        string            `json:"reason"`
	NeededBy      pgtype.Date       `json:"needed_by"`
	AccountID     *uuid.UUID        `json:"account_id"`
	AccountName   *string           `json:"account_name"`
	TicketID      *uuid.UUID        `json:"ticket_id"`
	TicketNumber  *int32            `json:"ticket_number"`
	EstimateMinor int64             `json:"estimate_minor"`
	Status        string            `json:"status"`
	CreatedBy     *string           `json:"created_by"`
	CreatedByYou  bool              `json:"created_by_you"`
	CreatedAt     time.Time         `json:"created_at"`
	DecidedBy     *string           `json:"decided_by"`
	DecidedAt     *time.Time        `json:"decided_at"`
	DecisionNote  *string           `json:"decision_note"`
	Items         []RequisitionItem `json:"items"`
	Quotations    *Comparison       `json:"quotations"`
	OrderID       *uuid.UUID        `json:"order_id"`
	Budget        *Budget           `json:"budget"`
	Rules         Rules             `json:"rules"`
	Can           []string          `json:"can"`
}

func loadRequisition(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string, lock bool) (r dbgen.GetRequisitionRow, b dbgen.FinanceBook, err error) {
	if r, err = q.GetRequisition(ctx, id); accounting.Found(err, "request") != nil {
		return r, b, accounting.Found(err, "request")
	}
	d := deed{may: permission, view: authorization.RequisitionView, what: "request", lock: lock, owners: []uuid.UUID{r.ProcurementPurchaseRequisition.CreatedBy}}
	if b, err = enter(ctx, q, p, r.ProcurementPurchaseRequisition.BookID, d); err != nil || !lock {
		return r, b, err
	}
	r, err = q.GetRequisition(ctx, id)
	return r, b, err
}

func (s *Service) Requisition(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Requisition, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		row, b, err := loadRequisition(ctx, q, p, id, authorization.RequisitionView, false)
		if err != nil {
			return err
		}
		r := row.ProcurementPurchaseRequisition
		rules, err := q.PurchasingRules(ctx, b.ID)
		if err != nil {
			return err
		}
		items, err := q.ListRequisitionItems(ctx, id)
		if err != nil {
			return err
		}
		out = Requisition{
			ID: r.ID, BookID: b.ID, Currency: b.Currency, Number: r.Number, Title: r.Title, Reason: r.Reason, NeededBy: r.NeededBy, AccountID: r.AccountID,
			AccountName: row.AccountName, TicketID: r.TicketID, TicketNumber: row.TicketNumber, EstimateMinor: r.EstimateMinor, Status: r.Status,
			CreatedBy: row.CreatedByName, CreatedByYou: r.CreatedBy == p.UserID, CreatedAt: r.CreatedAt, DecidedBy: row.DecidedByName, DecidedAt: r.DecidedAt,
			DecisionNote: r.DecisionNote, Rules: rulesOf(rules), Can: can(p, b),
			Items: httpx.Convert(items, func(i dbgen.ProcurementRequisitionItem) RequisitionItem {
				return RequisitionItem{i.ID, NewRequisitionItem{i.Description, i.Unit, i.Quantity, i.EstimateMinor, i.PartID}}
			}),
		}
		// What vendors ask is for those who compare it, not for whoever needs the thing.
		if p.Holds(authorization.RequisitionView, accounting.At(b)) {
			if out.Quotations, err = compare(ctx, q, r.ID); err != nil {
				return err
			}
			if r.AccountID != nil {
				if out.Budget, err = budget(ctx, q, b, *r.AccountID, r.EstimateMinor, nil); err != nil {
					return err
				}
			}
		}
		o, err := q.LiveOrderOf(ctx, id)
		if err == nil {
			out.OrderID = &o
		}
		if database.IsNoRows(err) {
			err = nil
		}
		return err
	})
	return out, err
}

func (s *Service) decideRequisition(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission, status string, note *string, from ...string) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		row, b, err := loadRequisition(ctx, q, p, id, permission, true)
		if err != nil {
			return err
		}
		if err := accounting.CheckReason(note); err != nil {
			return err
		}
		r := row.ProcurementPurchaseRequisition
		switch own := r.CreatedBy == p.UserID; {
		case status == withdrawn && !own && !p.Holds(authorization.RequisitionView, accounting.At(b)):
			return apperr.NotFound("request")
		case status == withdrawn && !own:
			return apperr.Forbidden(permission)
		case status != withdrawn && own:
			return apperr.New(http.StatusForbidden, "SELF_APPROVAL", "Someone else has to decide this, because you asked for it.")
		}
		if status != accepted {
			if err := noOrder(ctx, q, id); err != nil {
				return err
			}
			if asked, err := q.QuotationRequestOf(ctx, id); err == nil && asked.Status == open {
				return apperr.Conflict("QUOTATIONS_OPEN", "Vendors are working on quotations. Cancel the request to them first.")
			} else if err != nil && !database.IsNoRows(err) {
				return err
			}
		}
		n, err := q.DecideRequisition(ctx, dbgen.DecideRequisitionParams{Status: status, DecidedBy: &p.UserID, DecisionNote: note, ID: id, FromStatuses: from})
		if err := moved(n, err, "This request is decided already."); err != nil {
			return err
		}
		title := map[string]string{accepted: "We will buy what you asked for: ", declined: "Not approved: ", withdrawn: ""}[status]
		if title != "" {
			if err := tellPerson(ctx, q, b, r.CreatedBy, p.UserID, notification.Announcement{
				Title: title + r.Title, Path: requestPath(id), SubjectType: "requisition", SubjectID: id,
			}); err != nil {
				return err
			}
		}
		action := map[string]string{accepted: "approve", declined: "decline", withdrawn: "withdraw"}[status]
		return accounting.Record(ctx, q, p, b, "procurement.requisition."+action, "requisition", id, requestName(r), nil)
	})
}

// noOrder refuses to give up a request that an order was made for.
func noOrder(ctx context.Context, q *dbgen.Queries, requisitionID uuid.UUID) error {
	_, err := q.LiveOrderOf(ctx, requisitionID)
	if database.IsNoRows(err) {
		return nil
	}
	if err == nil {
		err = apperr.Conflict("ORDER_EXISTS", "There is an order for this request already.")
	}
	return err
}

// AcceptRequisition takes a request on. It allows no spending yet: that is decided when the price is known.
func (s *Service) AcceptRequisition(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.decideRequisition(ctx, p, id, authorization.RequisitionDecide, accepted, nil, requested)
}

func (s *Service) DeclineRequisition(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.decideRequisition(ctx, p, id, authorization.RequisitionDecide, declined, &in.Reason, requested, accepted)
}

func (s *Service) WithdrawRequisition(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.decideRequisition(ctx, p, id, authorization.RequisitionCreate, withdrawn, nil, requested, accepted)
}
