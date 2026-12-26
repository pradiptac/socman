package document

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// Who a document is for, from many to few.
const (
	forEveryone  = "everyone"
	forOwners    = "owners"
	forCommittee = "committee"
	forOffice    = "office"
	forUnit      = "unit"
)

const withdrawn = "withdrawn"

// Service is the library of a society: documents that it shares with some or all of its people.
type Service struct {
	db    *database.DB
	files Store
}

func NewService(db *database.DB, files Store) *Service { return &Service{db, files} }

func (s *Service) Routes() []httpx.Route {
	society := endpoint.Record{Param: "societyId", What: "society"}
	one := endpoint.Record{Param: "documentId", What: "document"}
	route := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	view, manage := authorization.DocumentView, authorization.DocumentManage
	return []httpx.Route{
		route("GET", "/societies/{societyId}/documents", view, s.list),
		route("POST", "/societies/{societyId}/documents", manage, endpoint.CreateOnce(society, s.Create)),
		route("GET", "/documents/{documentId}", view, endpoint.Get(one, s.Get)),
		route("PATCH", "/documents/{documentId}", manage, endpoint.Act(one, s.Update)),
		route("POST", "/documents/{documentId}/versions", manage, NewShelf(s.db, s.files).Attach(one, s.mayAdd, s.addVersion)),
		route("GET", "/documents/{documentId}/download-url", authorization.DocumentDownload, s.download),
		route("POST", "/documents/{documentId}/withdraw", manage, endpoint.Act(one, s.Withdraw)),
		route("POST", "/documents/{documentId}/restore", manage, endpoint.Do(one, s.Restore)),
		route("GET", "/societies/{societyId}/retention", authorization.RetentionManage, endpoint.Get(society, s.Retention)),
		route("PUT", "/societies/{societyId}/retention", authorization.RetentionManage, endpoint.Act(society, s.SetRetention)),
	}
}

// audiences are the groups that the reader belongs to, and whether they look after the library. The people of
// a unit are looked up for each document, because it matters when they came.
func audiences(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, at authorization.Resource) ([]string, bool, error) {
	if p.Holds(authorization.DocumentManage, at) {
		return []string{forEveryone, forOwners, forCommittee, forOffice, forUnit}, true, nil
	}
	if p.Holds(authorization.CommitteeParticipate, at) {
		return []string{forEveryone, forOwners, forCommittee}, false, nil
	}
	owner, err := q.OwnsAUnit(ctx, dbgen.OwnsAUnitParams{SocietyID: at.SocietyID, UserID: p.UserID})
	if err != nil || !owner {
		return []string{forEveryone}, false, err
	}
	return []string{forEveryone, forOwners}, false, nil
}

type ListItem struct {
	ID       uuid.UUID `json:"id"`
	Title    string    `json:"title"`
	Category string    `json:"category"`
	Audience string    `json:"audience"`
	// UnitID and UnitCode are set for a document that is for one unit.
	UnitID    *uuid.UUID `json:"unit_id"`
	UnitCode  *string    `json:"unit_code"`
	Sensitive bool       `json:"sensitive"`
	Status    string     `json:"status"`
	UpdatedAt time.Time  `json:"updated_at"`
	// File is the newest version. It is null when no file arrived yet.
	File *FileInfo `json:"file"`
}

type FileInfo struct {
	Number    int32  `json:"number"`
	FileName  string `json:"file_name"`
	SizeBytes int64  `json:"size_bytes"`
	// Scan is waiting, clean, infected or not_needed.
	Scan string `json:"scan"`
}

func item(d dbgen.DocumentsDocument, unitCode *string) ListItem {
	return ListItem{ID: d.ID, Title: d.Title, Category: d.Category, Audience: d.Audience, UnitID: d.UnitID, UnitCode: unitCode, Sensitive: d.Sensitive, Status: d.Status, UpdatedAt: d.UpdatedAt}
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "societyId", "society")
	if err != nil {
		return err
	}
	c, err := httpx.ParseCursor(r)
	if err != nil {
		return err
	}
	ask := r.URL.Query()
	var unit *uuid.UUID
	if text := ask.Get("unit_id"); text != "" {
		asked, err := uuid.Parse(text)
		if err != nil {
			return apperr.BadRequest("unit_id is not valid.")
		}
		unit = &asked
	}
	var page httpx.PageOf[ListItem]
	ctx, p := r.Context(), authorization.FromContext(r.Context())
	if err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, id)
		if err != nil {
			return err
		}
		// Like notices, documents are for everyone in the society, also for those whose role counts for one team.
		if err := p.RequireSomewhere(authorization.DocumentView); err != nil {
			return err
		}
		groups, manages, err := audiences(ctx, q, p, tenancy.At(society))
		if err != nil {
			return err
		}
		rows, err := q.ListDocuments(ctx, dbgen.ListDocumentsParams{
			SocietyID: id, Audiences: groups, UserID: p.UserID, UnitID: unit, Manages: manages, Withdrawn: manages && ask.Get("withdrawn") == "true",
			Category: ask.Get("category"), Search: strings.TrimSpace(ask.Get("search")), BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
		})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListDocumentsRow) (time.Time, uuid.UUID) {
				return r.DocumentsDocument.UpdatedAt, r.DocumentsDocument.ID
			},
			func(r dbgen.ListDocumentsRow) ListItem {
				out := item(r.DocumentsDocument, r.UnitCode)
				if r.FileName != nil {
					out.File = &FileInfo{r.VersionNumber, *r.FileName, *r.SizeBytes, *r.Scan}
				}
				return out
			})
		return err
	}); err != nil {
		return err
	}
	return httpx.Page(w, r, page)
}

// load finds a document that the reader may see. Any other does not exist for them.
func load(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, lock bool) (d dbgen.DocumentsDocument, manages bool, err error) {
	if lock {
		d, err = q.LockDocument(ctx, id)
	} else {
		d, err = q.GetDocument(ctx, id)
	}
	if database.IsNoRows(err) || err == nil && p.SocietyID != uuid.Nil && p.SocietyID != d.SocietyID {
		return d, false, apperr.NotFound("document")
	}
	if err != nil {
		return d, false, err
	}
	if err := p.RequireSomewhere(authorization.DocumentView); err != nil {
		return d, false, err
	}
	groups, manages, err := audiences(ctx, q, p, place(d))
	if err != nil {
		return d, manages, err
	}
	mine := slices.Contains(groups, d.Audience)
	if d.Audience == forUnit && !manages {
		if mine, err = q.MayReadUnitDocument(ctx, dbgen.MayReadUnitDocumentParams{DocumentID: d.ID, UserID: p.UserID}); err != nil {
			return d, manages, err
		}
	}
	if !mine || d.Status == withdrawn && !manages {
		err = apperr.NotFound("document")
	}
	return d, manages, err
}

func place(d dbgen.DocumentsDocument) authorization.Resource {
	return authorization.Resource{ID: d.ID, TenantID: d.TenantID, SocietyID: d.SocietyID}
}

// change runs fn on a locked document for someone who looks after the library.
func (s *Service) change(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, dbgen.DocumentsDocument) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		d, _, err := load(ctx, q, p, id, true)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.DocumentManage, place(d)); err != nil {
			return err
		}
		return fn(q, d)
	})
}

func record(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action string, societyID, id uuid.UUID, metadata map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: &p.TenantID, SocietyID: &societyID, ActorID: &p.UserID, Action: action,
		ResourceType: "document", ResourceID: &id, Outcome: audit.Success, Metadata: metadata,
	})
}

type Document struct {
	ListItem
	Description     *string `json:"description"`
	WithdrawnReason *string `json:"withdrawn_reason"`
	Version         int32   `json:"version"`
	// Versions and Readers are null for those who only read. Readers holds who opened a sensitive document.
	Versions []Version `json:"versions"`
	Readers  []Reader  `json:"readers"`
}

type Version struct {
	FileInfo
	AddedAt time.Time `json:"added_at"`
	AddedBy string    `json:"added_by"`
}

type Reader struct {
	Name     string    `json:"name"`
	Number   int32     `json:"number"`
	OpenedAt time.Time `json:"opened_at"`
}

func (s *Service) Get(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Document, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		d, manages, err := load(ctx, q, p, id, false)
		if err != nil {
			return err
		}
		var unitCode *string
		if d.UnitID != nil {
			u, err := q.GetUnit(ctx, *d.UnitID)
			if err != nil {
				return err
			}
			unitCode = &u.Code
		}
		out = Document{ListItem: item(d, unitCode), Description: d.Description, Version: d.Version}
		versions, err := q.ListDocumentVersions(ctx, id)
		if err != nil {
			return err
		}
		if len(versions) > 0 {
			out.File = &FileInfo{versions[0].Number, versions[0].DocumentsFile.FileName, versions[0].DocumentsFile.SizeBytes, versions[0].DocumentsFile.Scan}
		}
		if !manages {
			if out.File == nil {
				return apperr.NotFound("document")
			}
			return nil
		}
		out.WithdrawnReason = d.WithdrawnReason
		out.Versions = make([]Version, len(versions))
		for i, v := range versions {
			out.Versions[i] = Version{FileInfo{v.Number, v.DocumentsFile.FileName, v.DocumentsFile.SizeBytes, v.DocumentsFile.Scan}, v.CreatedAt, name(v.CreatedByName)}
		}
		readers, err := q.ListDocumentReaders(ctx, id)
		if err != nil {
			return err
		}
		out.Readers = make([]Reader, len(readers))
		for i, r := range readers {
			out.Readers[i] = Reader{r.Name, r.Number, r.OccurredAt}
		}
		return nil
	})
	return out, err
}

func name(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

type NewDocument struct {
	Title       string  `json:"title"`
	Category    string  `json:"category"`
	Description *string `json:"description"`
	Audience    string  `json:"audience"`
	// UnitID says for which unit a document is that is not for a group.
	UnitID    *uuid.UUID `json:"unit_id"`
	Sensitive bool       `json:"sensitive"`
}

func (in *NewDocument) check(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID) error {
	in.Title, in.Description = strings.TrimSpace(in.Title), validate.Clean(in.Description)
	var v validate.Validator
	v.Text("title", in.Title, 200)
	v.OneOf("category", in.Category, "rules", "minutes", "accounts", "contracts", "plans", "forms", "other")
	v.Optional("description", in.Description, 1000)
	v.OneOf("audience", in.Audience, forEveryone, forOwners, forCommittee, forOffice, forUnit)
	if in.Audience != forUnit {
		in.UnitID = nil
		return v.Err()
	}
	known := false
	if in.UnitID != nil {
		u, err := q.GetUnit(ctx, *in.UnitID)
		if err != nil && !database.IsNoRows(err) {
			return err
		}
		known = err == nil && u.SocietyID == societyID
	}
	v.Check(known, "unit_id", "Choose a unit of this society.")
	return v.Err()
}

// Create describes a document. Its file follows as the first version, and only then do others see it.
func (s *Service) Create(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewDocument, key string) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.DocumentManage, tenancy.At(society)); err != nil {
			return err
		}
		if err := in.check(ctx, q, societyID); err != nil {
			return err
		}
		id, err = idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: "documents.document.create", TenantID: &p.TenantID, ActorID: p.UserID, Input: []any{societyID, in}},
			func() (uuid.UUID, error) {
				made, err := q.CreateDocument(ctx, dbgen.CreateDocumentParams{
					TenantID: p.TenantID, SocietyID: societyID, Title: in.Title, Category: in.Category, Description: in.Description,
					Audience: in.Audience, UnitID: in.UnitID, Sensitive: in.Sensitive, CreatedBy: p.UserID,
				})
				if err != nil {
					return made, err
				}
				return made, record(ctx, q, p, "documents.document.create", societyID, made,
					map[string]any{"target": in.Title, "audience": in.Audience, "unit_id": in.UnitID, "sensitive": in.Sensitive})
			})
		return err
	})
	return id, err
}

type DocumentChange struct {
	NewDocument
	Version int32 `json:"version"`
}

func (s *Service) Update(ctx context.Context, p *authorization.Principal, id uuid.UUID, in DocumentChange) error {
	return s.change(ctx, p, id, func(q *dbgen.Queries, d dbgen.DocumentsDocument) error {
		if err := in.check(ctx, q, d.SocietyID); err != nil {
			return err
		}
		n, err := q.UpdateDocument(ctx, dbgen.UpdateDocumentParams{
			Title: in.Title, Category: in.Category, Description: in.Description, Audience: in.Audience, UnitID: in.UnitID, Sensitive: in.Sensitive, ID: id, Version: in.Version,
		})
		if err == nil && n == 0 {
			err = apperr.StaleVersion()
		}
		if err != nil {
			return err
		}
		return record(ctx, q, p, "documents.document.update", d.SocietyID, id, map[string]any{
			"target": in.Title, "audience": in.Audience, "audience_before": d.Audience, "unit_id": in.UnitID, "unit_before": d.UnitID, "sensitive": in.Sensitive, "sensitive_before": d.Sensitive,
		})
	})
}

func (s *Service) mayAdd(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (uuid.UUID, error) {
	d, _, err := load(ctx, q, p, id, true)
	if err == nil {
		err = p.Require(authorization.DocumentManage, place(d))
	}
	if err == nil && d.Status == withdrawn {
		err = apperr.Conflict("WITHDRAWN", "This document was withdrawn. Bring it back before you add a version.")
	}
	return d.SocietyID, err
}

func (s *Service) addVersion(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id, fileID uuid.UUID) error {
	d, err := q.GetDocument(ctx, id)
	if err != nil {
		return err
	}
	number, err := q.AddDocumentVersion(ctx, dbgen.AddDocumentVersionParams{FileID: fileID, CreatedBy: p.UserID, DocumentID: id})
	if err != nil {
		return err
	}
	if err := record(ctx, q, p, "documents.document.add_version", d.SocietyID, id, map[string]any{"target": d.Title, "version": number, "file_id": fileID}); err != nil {
		return err
	}
	if number != 1 || d.Audience != forUnit {
		return nil
	}
	return tellUnit(ctx, q, p, d)
}

// tellUnit tells the people of the unit about a new document. An email leaves our control, so it does not
// name a sensitive one.
func tellUnit(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, d dbgen.DocumentsDocument) error {
	u, err := q.GetUnit(ctx, *d.UnitID)
	if err != nil {
		return err
	}
	title := "New document for " + u.Code + ": " + d.Title
	if d.Sensitive {
		title = "New document for " + u.Code
	}
	people, err := q.ListDocumentUnitReaders(ctx, d.ID)
	if err != nil {
		return err
	}
	for _, id := range people {
		if id == nil || *id == p.UserID {
			continue
		}
		if err := notification.Announce(ctx, q, d.TenantID, notification.Announcement{
			SocietyID: d.SocietyID, Topic: notification.Notices, Title: title, Path: "/documents/" + d.ID.String(),
			SubjectType: "document", SubjectID: d.ID, UserID: id,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) download(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "documentId", "document")
	if err != nil {
		return err
	}
	number := 0
	if text := r.URL.Query().Get("version"); text != "" {
		if number, err = strconv.Atoi(text); err != nil || number < 1 {
			return apperr.BadRequest("version must be a number.")
		}
	}
	out, err := s.Download(r.Context(), authorization.FromContext(r.Context()), id, number)
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusOK, out)
}

// Download makes a link to a version, or to the newest one for number 0. Older ones are for those who look
// after the library, so that nobody acts on rules that no longer apply.
func (s *Service) Download(ctx context.Context, p *authorization.Principal, id uuid.UUID, number int) (out Download, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		d, manages, err := load(ctx, q, p, id, false)
		if err != nil {
			return err
		}
		if err := p.RequireSomewhere(authorization.DocumentDownload); err != nil {
			return err
		}
		versions, err := q.ListDocumentVersions(ctx, id)
		if err != nil {
			return err
		}
		i := 0
		if number != 0 {
			i = slices.IndexFunc(versions, func(v dbgen.ListDocumentVersionsRow) bool { return int(v.Number) == number })
		}
		if i < 0 || i >= len(versions) || i > 0 && !manages {
			return apperr.NotFound("version")
		}
		if out, err = Open(ctx, s.files, versions[i].DocumentsFile); err != nil || !d.Sensitive {
			return err
		}
		return record(ctx, q, p, "documents.document.open", d.SocietyID, id, map[string]any{"target": d.Title, "version": versions[i].Number})
	})
	return out, err
}

type Reason struct {
	Reason string `json:"reason"`
}

// Withdraw hides a document from those who read. Nothing is lost: it can be brought back.
func (s *Service) Withdraw(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Reason) error {
	return s.change(ctx, p, id, func(q *dbgen.Queries, d dbgen.DocumentsDocument) error {
		in.Reason = strings.TrimSpace(in.Reason)
		var v validate.Validator
		v.Text("reason", in.Reason, 500)
		if err := v.Err(); err != nil {
			return err
		}
		if d.Status == withdrawn {
			return apperr.Conflict("WITHDRAWN", "This document was already withdrawn.")
		}
		if err := q.SetDocumentWithdrawn(ctx, dbgen.SetDocumentWithdrawnParams{Reason: &in.Reason, ID: id}); err != nil {
			return err
		}
		return record(ctx, q, p, "documents.document.withdraw", d.SocietyID, id, map[string]any{"target": d.Title, "reason": in.Reason})
	})
}

func (s *Service) Restore(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.change(ctx, p, id, func(q *dbgen.Queries, d dbgen.DocumentsDocument) error {
		if d.Status != withdrawn {
			return apperr.Conflict("NOT_WITHDRAWN", "This document was not withdrawn.")
		}
		if err := q.SetDocumentWithdrawn(ctx, dbgen.SetDocumentWithdrawnParams{ID: id}); err != nil {
			return err
		}
		return record(ctx, q, p, "documents.document.restore", d.SocietyID, id, map[string]any{"target": d.Title})
	})
}
