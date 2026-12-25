package maintenance

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

// maxPhotos is how many the resident may add, and the staff again.
const maxPhotos = 5

// upload receives a file for a record.
func upload(rec endpoint.Record, fn func(context.Context, *authorization.Principal, uuid.UUID, document.Upload) error) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		file, err := document.Receive(w, r)
		if err != nil {
			return err
		}
		if err := fn(r.Context(), authorization.FromContext(r.Context()), id, file); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
}

// AddPhoto keeps what can be seen on a photo and nothing else that the file holds, such as the place.
func (s *Service) AddPhoto(ctx context.Context, p *authorization.Principal, id uuid.UUID, up document.Upload) error {
	check := func(q *dbgen.Queries, t *ticket) error {
		n, err := q.CountTicketPhotos(ctx, dbgen.CountTicketPhotosParams{TicketID: id, ByStaff: !t.own})
		if err == nil && n >= maxPhotos {
			err = apperr.Conflict("TOO_MANY", "There are already 5 photos.")
		}
		return err
	}
	var societyID uuid.UUID
	if err := s.take(ctx, p, id, toComment, func(q *dbgen.Queries, t *ticket) error {
		societyID = t.SocietyID
		return check(q, t)
	}); err != nil {
		return err
	}
	photo, err := up.Photo(ctx)
	if err != nil {
		return err
	}
	// The upload may take a while, so no transaction is open during it.
	row, err := photo.Save(ctx, s.files, p, societyID)
	if err != nil {
		return err
	}
	return s.take(ctx, p, id, toComment, func(q *dbgen.Queries, t *ticket) error {
		if err := check(q, t); err != nil {
			return err
		}
		if _, err := q.CreateFile(ctx, row); err != nil {
			return err
		}
		if err := q.AddTicketPhoto(ctx, dbgen.AddTicketPhotoParams{TenantID: t.TenantID, SocietyID: t.SocietyID, TicketID: id, FileID: row.ID, ByStaff: !t.own}); err != nil {
			return err
		}
		return t.record(ctx, q, p, "maintenance.ticket.add_photo", map[string]any{"file_id": row.ID})
	})
}

// TicketPhoto is a link that works for a short time.
type TicketPhoto struct {
	ID uuid.UUID `json:"id"`
	// ByStaff tells photos of the work from those of whoever asked.
	ByStaff   bool      `json:"by_staff"`
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (s *Service) Photos(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out []TicketPhoto, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := load(ctx, q, p, id, false); err != nil {
			return err
		}
		rows, err := q.ListTicketPhotos(ctx, id)
		if err != nil {
			return err
		}
		out = []TicketPhoto{}
		for _, r := range rows {
			link, err := document.Open(ctx, s.files, r.DocumentsFile)
			if err != nil {
				return err
			}
			out = append(out, TicketPhoto{r.PhotoID, r.ByStaff, link.URL, link.ExpiresAt})
		}
		return nil
	})
	return out, err
}
