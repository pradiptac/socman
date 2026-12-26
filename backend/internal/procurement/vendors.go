package procurement

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/approval"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

type VendorListItem struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Supplies  string    `json:"supplies"`
	Status    string    `json:"status"`
	OwedMinor int64     `json:"owed_minor"`
}

// paged answers with a page of a list in a book, narrowed by what the address says.
func paged[T any](rec endpoint.Record, fn func(context.Context, *authorization.Principal, uuid.UUID, *http.Request, httpx.Cursor) (httpx.PageOf[T], error)) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		c, err := httpx.ParseCursor(r)
		if err != nil {
			return err
		}
		page, err := fn(r.Context(), authorization.FromContext(r.Context()), id, r, c)
		if err != nil {
			return err
		}
		return httpx.Page(w, r, page)
	}
}

func (s *Service) getVendors(rec endpoint.Record) httpx.HandlerFunc {
	return paged(rec, func(ctx context.Context, p *authorization.Principal, id uuid.UUID, r *http.Request, c httpx.Cursor) (page httpx.PageOf[VendorListItem], err error) {
		status := r.URL.Query().Get("status")
		var v validate.Validator
		v.OneOf("status", status, "", fresh, approved, declined, blocked)
		if err := v.Err(); err != nil {
			return page, err
		}
		err = s.inBook(ctx, p, id, deed{may: authorization.VendorView, view: authorization.VendorView}, func(q *dbgen.Queries, _ dbgen.FinanceBook) error {
			rows, err := q.ListVendors(ctx, dbgen.ListVendorsParams{
				BookID: id, Status: status, Search: strings.TrimSpace(r.URL.Query().Get("search")), BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
			})
			page = httpx.NewPage(rows, c,
				func(r dbgen.ListVendorsRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
				func(r dbgen.ListVendorsRow) VendorListItem {
					return VendorListItem{r.ID, r.Name, r.Supplies, r.Status, r.OwedMinor}
				})
			return err
		})
		return page, err
	})
}

type NewVendor struct {
	Name     string  `json:"name"`
	Supplies string  `json:"supplies"`
	Tax      *string `json:"tax_number"`
	Address  *string `json:"address"`
	Email    *string `json:"email"`
	Phone    *string `json:"phone"`
	Note     *string `json:"note"`
}

func (in *NewVendor) check() error {
	in.Name, in.Supplies = strings.TrimSpace(in.Name), strings.TrimSpace(in.Supplies)
	for _, field := range []**string{&in.Tax, &in.Address, &in.Email, &in.Phone, &in.Note} {
		*field = validate.Clean(*field)
	}
	var v validate.Validator
	v.Text("name", in.Name, 160)
	v.Text("supplies", in.Supplies, 200)
	v.Optional("tax_number", in.Tax, 40)
	v.Optional("address", in.Address, 500)
	v.Optional("phone", in.Phone, 40)
	v.Optional("note", in.Note, 1000)
	if in.Email != nil {
		v.Email("email", *in.Email)
	}
	return v.Err()
}

func vendorPath(id uuid.UUID) string { return "/purchasing/vendors/" + id.String() }

// joining is the approval of a new vendor. Whoever added them cannot give it.
func joining(b dbgen.FinanceBook, id uuid.UUID, name string) approval.Subject {
	return approval.Subject{
		Kind: approval.Vendor, ID: id, TenantID: b.TenantID, SocietyID: b.SocietyID, ClubID: b.ClubID, Summary: "Vendor " + name,
		Permission: authorization.VendorApprove, Path: vendorPath(id),
	}
}

func (s *Service) AddVendor(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in NewVendor) (id uuid.UUID, err error) {
	err = s.inBook(ctx, p, bookID, deed{may: authorization.VendorManage, view: authorization.VendorView, lock: true}, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		if err := in.check(); err != nil {
			return err
		}
		id, err = q.CreateVendor(ctx, dbgen.CreateVendorParams{
			TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, Name: in.Name, Supplies: in.Supplies, TaxNumber: in.Tax,
			Address: in.Address, Email: in.Email, Phone: in.Phone, Note: in.Note, CreatedBy: p.UserID,
		})
		if err != nil {
			return vendorName(err)
		}
		if err := approval.Open(ctx, q, p, joining(b, id, in.Name)); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "procurement.vendor.create", "vendor", id, in.Name, nil)
	})
	return id, err
}

func vendorName(err error) error {
	if database.IsUniqueViolation(err) {
		return accounting.Field("name", "There is already a vendor with this name.")
	}
	return err
}

type Contact struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Email *string   `json:"email"`
	Phone *string   `json:"phone"`
	// Login is "none", "invited" or "active".
	Login string `json:"login"`
}

type Document struct {
	ID        uuid.UUID   `json:"id"`
	Kind      string      `json:"kind"`
	Title     string      `json:"title"`
	ExpiresOn pgtype.Date `json:"expires_on"`
	FileName  *string     `json:"file_name"`
}

// BankDetails never hold the whole account number.
type BankDetails struct {
	ID        uuid.UUID `json:"id"`
	Holder    string    `json:"holder"`
	BankName  string    `json:"bank_name"`
	BankCode  string    `json:"bank_code"`
	Ending    string    `json:"ending"`
	Status    string    `json:"status"`
	HasProof  bool      `json:"has_proof"`
	CreatedAt time.Time `json:"created_at"`
	CreatedBy *string   `json:"created_by"`
	CanDecide bool      `json:"can_decide"`
}

// Performance is how a vendor did so far.
type Performance struct {
	OrdersReceived int64 `json:"orders_received"`
	OnTime         int64 `json:"on_time"`
	Ratings        int64 `json:"ratings"`
	// AverageRating is from 1 to 5, or null without a rating.
	AverageRating *float64 `json:"average_rating"`
	Asked         int64    `json:"asked"`
	Quoted        int64    `json:"quoted"`
}

type Vendor struct {
	ID       uuid.UUID `json:"id"`
	BookID   uuid.UUID `json:"book_id"`
	Currency string    `json:"currency"`
	NewVendor
	Status      string              `json:"status"`
	Reason      *string             `json:"reason"`
	CreatedBy   *string             `json:"created_by"`
	Version     int32               `json:"version"`
	Contacts    []Contact           `json:"contacts"`
	Documents   []Document          `json:"documents"`
	BankDetails []BankDetails       `json:"bank_details"`
	Performance Performance         `json:"performance"`
	Decisions   []approval.Decision `json:"decisions"`
	CanDecide   bool                `json:"can_decide"`
	Can         []string            `json:"can"`
}

// loadVendor reads a vendor for someone who may do something with it.
func loadVendor(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string, lock bool) (dbgen.GetVendorRow, dbgen.FinanceBook, error) {
	r, err := q.GetVendor(ctx, id)
	if err := accounting.Found(err, "vendor"); err != nil {
		return r, dbgen.FinanceBook{}, err
	}
	view := authorization.VendorView
	if permission == authorization.PortalUse || permission == authorization.PortalView {
		view = authorization.PortalView
	}
	b, err := enter(ctx, q, p, r.ProcurementVendor.BookID, deed{may: permission, view: view, what: "vendor", lock: lock, owners: r.Owners})
	if err == nil && lock {
		r, err = q.GetVendor(ctx, id) // It may have changed while waiting for the lock.
	}
	return r, b, err
}

func (s *Service) changeVendor(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.FinanceBook, dbgen.ProcurementVendor) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadVendor(ctx, q, p, id, permission, true)
		if err != nil {
			return err
		}
		return fn(q, b, r.ProcurementVendor)
	})
}

// papers reads what a vendor sees of itself as well.
func papers(ctx context.Context, q *dbgen.Queries, id uuid.UUID) (contacts []Contact, documents []Document, bank []dbgen.ListVendorBankDetailsRow, err error) {
	people, err := q.ListVendorContacts(ctx, id)
	if err != nil {
		return nil, nil, nil, err
	}
	docs, err := q.ListVendorDocuments(ctx, id)
	if err != nil {
		return nil, nil, nil, err
	}
	bank, err = q.ListVendorBankDetails(ctx, id)
	return httpx.Convert(people, func(c dbgen.ListVendorContactsRow) Contact {
			login := "none"
			if c.LoginStatus != nil {
				login = map[bool]string{true: "invited", false: active}[*c.LoginStatus == "pending"]
			}
			return Contact{c.ID, c.Name, c.Email, c.Phone, login}
		}), httpx.Convert(docs, func(d dbgen.ListVendorDocumentsRow) Document {
			return Document{d.ID, d.Kind, d.Title, d.ExpiresOn, d.FileName}
		}), bank, err
}

func (s *Service) Vendor(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Vendor, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadVendor(ctx, q, p, id, authorization.VendorView, false)
		if err != nil {
			return err
		}
		v := r.ProcurementVendor
		out = Vendor{
			ID: v.ID, BookID: b.ID, Currency: b.Currency, NewVendor: NewVendor{v.Name, v.Supplies, v.TaxNumber, v.Address, v.Email, v.Phone, v.Note},
			Status: v.Status, Reason: v.Reason, CreatedBy: r.CreatedByName, Version: v.Version, Can: can(p, b),
		}
		var bank []dbgen.ListVendorBankDetailsRow
		if out.Contacts, out.Documents, bank, err = papers(ctx, q, id); err != nil {
			return err
		}
		mayApprove := p.Holds(authorization.VendorApprove, accounting.At(b))
		out.BankDetails = httpx.Convert(bank, func(d dbgen.ListVendorBankDetailsRow) BankDetails {
			return BankDetails{
				d.ID, d.Holder, d.BankName, d.BankCode, d.Ending, d.Status, d.HasProof, d.CreatedAt, d.CreatedByName,
				mayApprove && d.Status == waiting && approval.MayDecide(p, d.CreatedBy, false, r.Owners),
			}
		})
		out.CanDecide = mayApprove && v.Status == fresh && approval.MayDecide(p, v.CreatedBy, false, r.Owners)
		did, err := q.VendorPerformance(ctx, id)
		if err != nil {
			return err
		}
		out.Performance = Performance{did.Received, did.OnTime, did.Ratings, nil, did.Invited, did.Quoted}
		if did.Ratings > 0 {
			out.Performance.AverageRating = &did.AverageRating
		}
		out.Decisions, err = approval.History(ctx, q, p, approval.Vendor, id)
		return err
	})
	return out, err
}

type VendorChange struct {
	NewVendor
	Version int32 `json:"version"`
}

func (s *Service) UpdateVendor(ctx context.Context, p *authorization.Principal, id uuid.UUID, in VendorChange) error {
	return s.changeVendor(ctx, p, id, authorization.VendorManage, func(q *dbgen.Queries, b dbgen.FinanceBook, old dbgen.ProcurementVendor) error {
		if err := in.check(); err != nil {
			return err
		}
		if err := accounting.One(q.UpdateVendor(ctx, dbgen.UpdateVendorParams{
			Name: in.Name, Supplies: in.Supplies, TaxNumber: in.Tax, Address: in.Address, Email: in.Email, Phone: in.Phone, Note: in.Note, ID: id, Version: in.Version,
		})); err != nil {
			return vendorName(err)
		}
		meta := map[string]any{}
		if old.Name != in.Name {
			meta["name_before"] = old.Name
		}
		return accounting.Record(ctx, q, p, b, "procurement.vendor.update", "vendor", id, in.Name, meta)
	})
}

func (s *Service) decideVendor(ctx context.Context, p *authorization.Principal, id uuid.UUID, outcome, status string, reason *string) error {
	return s.changeVendor(ctx, p, id, authorization.VendorApprove, func(q *dbgen.Queries, b dbgen.FinanceBook, v dbgen.ProcurementVendor) error {
		if err := accounting.CheckReason(reason); err != nil {
			return err
		}
		if _, err := approval.Close(ctx, q, p, joining(b, id, v.Name), outcome, reason); err != nil {
			return err
		}
		n, err := q.MoveVendor(ctx, dbgen.MoveVendorParams{Status: status, Reason: reason, ID: id, FromStatuses: []string{fresh}})
		if err := moved(n, err, "Somebody has decided about this vendor already."); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "procurement.vendor."+map[string]string{approved: "approve", declined: "decline"}[status], "vendor", id, v.Name, nil)
	})
}

func (s *Service) ApproveVendor(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.decideVendor(ctx, p, id, approval.Approved, approved, nil)
}

func (s *Service) DeclineVendor(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.decideVendor(ctx, p, id, approval.Rejected, declined, &in.Reason)
}

// BlockVendor stops buying from a vendor. Their logins see nothing here from then on.
func (s *Service) BlockVendor(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.changeVendor(ctx, p, id, authorization.VendorManage, func(q *dbgen.Queries, b dbgen.FinanceBook, v dbgen.ProcurementVendor) error {
		if err := in.Check(); err != nil {
			return err
		}
		n, err := q.MoveVendor(ctx, dbgen.MoveVendorParams{Status: blocked, Reason: &in.Reason, ID: id, FromStatuses: []string{approved}})
		if err := moved(n, err, "Only a vendor that was approved can be blocked."); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "procurement.vendor.block", "vendor", id, v.Name, map[string]any{"reason": in.Reason})
	})
}

func (s *Service) UnblockVendor(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeVendor(ctx, p, id, authorization.VendorApprove, func(q *dbgen.Queries, b dbgen.FinanceBook, v dbgen.ProcurementVendor) error {
		n, err := q.MoveVendor(ctx, dbgen.MoveVendorParams{Status: approved, ID: id, FromStatuses: []string{blocked}})
		if err := moved(n, err, "This vendor is not blocked."); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "procurement.vendor.unblock", "vendor", id, v.Name, nil)
	})
}

type NewContact struct {
	Name  string  `json:"name"`
	Email *string `json:"email"`
	Phone *string `json:"phone"`
}

func (s *Service) AddContact(ctx context.Context, p *authorization.Principal, vendorID uuid.UUID, in NewContact) (id uuid.UUID, err error) {
	err = s.changeVendor(ctx, p, vendorID, authorization.VendorManage, func(q *dbgen.Queries, b dbgen.FinanceBook, vendor dbgen.ProcurementVendor) error {
		in.Name, in.Email, in.Phone = strings.TrimSpace(in.Name), validate.Clean(in.Email), validate.Clean(in.Phone)
		var v validate.Validator
		v.Text("name", in.Name, 120)
		v.Optional("phone", in.Phone, 40)
		if in.Email != nil {
			v.Email("email", *in.Email)
		}
		if err := v.Err(); err != nil {
			return err
		}
		id, err = q.AddVendorContact(ctx, dbgen.AddVendorContactParams{
			TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, VendorID: vendorID, Name: in.Name, Email: in.Email, Phone: in.Phone,
		})
		if err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "procurement.vendor.add_contact", "vendor", vendorID, vendor.Name, map[string]any{"contact_id": id})
	})
	return id, err
}

func loadContact(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (dbgen.GetVendorContactRow, dbgen.ProcurementVendor, dbgen.FinanceBook, error) {
	c, err := q.GetVendorContact(ctx, id)
	if database.IsNoRows(err) || err == nil && (c.ProcurementVendorContact.RemovedAt != nil || c.ProcurementVendorContact.TenantID != p.TenantID) {
		return c, dbgen.ProcurementVendor{}, dbgen.FinanceBook{}, apperr.NotFound("contact")
	}
	if err != nil {
		return c, dbgen.ProcurementVendor{}, dbgen.FinanceBook{}, err
	}
	v, b, err := loadVendor(ctx, q, p, c.ProcurementVendorContact.VendorID, authorization.VendorManage, true)
	return c, v.ProcurementVendor, b, err
}

// InviteContact gives somebody of a vendor a login. It shows them that vendor and nothing else.
func (s *Service) InviteContact(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.logins.RegisterLogin(ctx, p, func(q *dbgen.Queries, register authorization.Register) error {
		c, vendor, b, err := loadContact(ctx, q, p, id)
		if err != nil {
			return err
		}
		person := c.ProcurementVendorContact
		switch {
		case vendor.Status != fresh && vendor.Status != approved:
			return apperr.Conflict("NOT_POSSIBLE", "This vendor is declined or blocked, so nobody can be invited.")
		case person.Email == nil:
			return apperr.Conflict("NO_EMAIL", "Add an email address first. The invitation goes there.")
		case person.UserID != nil && deref(c.LoginStatus) != "pending":
			return apperr.Conflict("ALREADY_HAS_LOGIN", "This person already has a login.")
		}
		userID, err := register(*person.Email, person.Name)
		if err != nil {
			return err
		}
		if userID == p.UserID {
			return apperr.Conflict("OWN_LOGIN", "You cannot be a contact of a vendor that you look after.")
		}
		if err := q.SetVendorContactLogin(ctx, dbgen.SetVendorContactLoginParams{UserID: &userID, ID: id}); database.IsUniqueViolation(err) {
			return apperr.Conflict("LOGIN_IN_USE", "Another contact of this vendor already uses the login with this email address.")
		} else if err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "procurement.vendor.invite", "vendor", vendor.ID, vendor.Name, map[string]any{"user_id": userID})
	})
}

func (s *Service) RemoveContact(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		_, vendor, b, err := loadContact(ctx, q, p, id)
		if err != nil {
			return err
		}
		n, err := q.RemoveVendorContact(ctx, id)
		if err := moved(n, err, "This contact is removed already."); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "procurement.vendor.remove_contact", "vendor", vendor.ID, vendor.Name, map[string]any{"contact_id": id})
	})
}

type NewDocument struct {
	Kind      string      `json:"kind"`
	Title     string      `json:"title"`
	ExpiresOn pgtype.Date `json:"expires_on"`
}

// AddDocument notes a paper of a vendor, such as a licence. Its file follows. People here and the vendor itself
// use it, each with their own permission.
func (s *Service) AddDocument(permission string) func(context.Context, *authorization.Principal, uuid.UUID, NewDocument) (uuid.UUID, error) {
	return func(ctx context.Context, p *authorization.Principal, vendorID uuid.UUID, in NewDocument) (id uuid.UUID, err error) {
		err = s.changeVendor(ctx, p, vendorID, permission, func(q *dbgen.Queries, b dbgen.FinanceBook, vendor dbgen.ProcurementVendor) error {
			in.Title = strings.TrimSpace(in.Title)
			var v validate.Validator
			v.Text("title", in.Title, 160)
			v.OneOf("kind", in.Kind, "registration", "tax", "licence", "insurance", "other")
			if in.ExpiresOn.Valid {
				v.Date("expires_on", in.ExpiresOn)
			}
			if err := v.Err(); err != nil {
				return err
			}
			id, err = q.AddVendorDocument(ctx, dbgen.AddVendorDocumentParams{
				TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, VendorID: vendorID, Kind: in.Kind, Title: in.Title, ExpiresOn: in.ExpiresOn, AddedBy: p.UserID,
			})
			if err != nil {
				return err
			}
			if err := watchDocument(ctx, q, b, id, in.ExpiresOn); err != nil {
				return err
			}
			return accounting.Record(ctx, q, p, b, "procurement.vendor.add_document", "vendor", vendorID, vendor.Name, map[string]any{"document": in.Title})
		})
		return id, err
	}
}

func loadDocument(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string, lock bool) (dbgen.ProcurementVendorDocument, dbgen.ProcurementVendor, dbgen.FinanceBook, error) {
	d, err := q.GetVendorDocument(ctx, id)
	if database.IsNoRows(err) || err == nil && d.RemovedAt != nil {
		return d, dbgen.ProcurementVendor{}, dbgen.FinanceBook{}, apperr.NotFound("document")
	}
	if err != nil {
		return d, dbgen.ProcurementVendor{}, dbgen.FinanceBook{}, err
	}
	v, b, err := loadVendor(ctx, q, p, d.VendorID, permission, lock)
	return d, v.ProcurementVendor, b, err
}

func (s *Service) attachDocument(rec endpoint.Record, permission string) httpx.HandlerFunc {
	return s.files.Attach(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (uuid.UUID, error) {
		d, _, b, err := loadDocument(ctx, q, p, id, permission, true)
		if err == nil && d.FileID != nil {
			err = apperr.Conflict("FILE_EXISTS", "This document already has a file. Add a new document instead.")
		}
		return b.SocietyID, err
	}, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id, fileID uuid.UUID) error {
		d, vendor, b, err := loadDocument(ctx, q, p, id, permission, true)
		if err != nil {
			return err
		}
		if err := q.SetVendorDocumentFile(ctx, dbgen.SetVendorDocumentFileParams{FileID: &fileID, ID: id}); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "procurement.vendor.add_file", "vendor", vendor.ID, vendor.Name, map[string]any{"document": d.Title, "file_id": fileID})
	})
}

func (s *Service) fetchDocument(rec endpoint.Record, permission string) httpx.HandlerFunc {
	return s.files.Fetch(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (*uuid.UUID, error) {
		d, _, _, err := loadDocument(ctx, q, p, id, permission, false)
		return d.FileID, err
	})
}

func (s *Service) RemoveDocument(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		d, vendor, b, err := loadDocument(ctx, q, p, id, authorization.VendorManage, true)
		if err != nil {
			return err
		}
		n, err := q.RemoveVendorDocument(ctx, id)
		if err := moved(n, err, "This document is removed already."); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "procurement.vendor.remove_document", "vendor", vendor.ID, vendor.Name, map[string]any{"document": d.Title})
	})
}

type VendorBalance struct {
	VendorID    uuid.UUID `json:"vendor_id"`
	Name        string    `json:"name"`
	BilledMinor int64     `json:"billed_minor"`
	PaidMinor   int64     `json:"paid_minor"`
	OwedMinor   int64     `json:"owed_minor"`
}

func (s *Service) getBalances(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		return endpoint.Get(rec, func(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out []VendorBalance, err error) {
			err = s.inBook(ctx, p, id, deed{may: authorization.VendorView, view: authorization.VendorView}, func(q *dbgen.Queries, _ dbgen.FinanceBook) error {
				var from, until pgtype.Date
				if from.Scan(r.URL.Query().Get("from")) != nil || until.Scan(r.URL.Query().Get("until")) != nil || !from.Valid || !until.Valid {
					return apperr.BadRequest("Choose the first and the last day.")
				}
				rows, err := q.VendorBalances(ctx, dbgen.VendorBalancesParams{BookID: id, FromDay: from, UntilDay: until})
				out = httpx.Convert(rows, func(r dbgen.VendorBalancesRow) VendorBalance {
					return VendorBalance{r.ID, r.Name, r.BilledMinor, r.PaidMinor, r.OwedMinor}
				})
				return err
			})
			return out, err
		})(w, r)
	}
}

// forVendor is an announcement about something a vendor can open.
func forVendor(title, path, kind string, id uuid.UUID) notification.Announcement {
	return notification.Announcement{Title: title, Path: path, SubjectType: kind, SubjectID: id}
}
