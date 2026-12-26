package document

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

// Shelf stores the files of a module and hands them out again.
type Shelf struct {
	db    *database.DB
	store Store
}

func NewShelf(db *database.DB, store Store) Shelf { return Shelf{db, store} }

// Attach receives a file for a record. Check says whether the reader may add it and in which society the
// record is; it runs before the upload and again before Keep, which connects the two.
func (s Shelf) Attach(rec endpoint.Record,
	check func(context.Context, *dbgen.Queries, *authorization.Principal, uuid.UUID) (uuid.UUID, error),
	keep func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id, fileID uuid.UUID) error,
) httpx.HandlerFunc {
	return s.attach(rec, false, check, keep)
}

// AttachPhoto is Attach for a photo or a picture. It keeps what can be seen on it and nothing else that the
// file holds, such as the place.
func (s Shelf) AttachPhoto(rec endpoint.Record,
	check func(context.Context, *dbgen.Queries, *authorization.Principal, uuid.UUID) (uuid.UUID, error),
	keep func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id, fileID uuid.UUID) error,
) httpx.HandlerFunc {
	return s.attach(rec, true, check, keep)
}

func (s Shelf) attach(rec endpoint.Record, photo bool,
	check func(context.Context, *dbgen.Queries, *authorization.Principal, uuid.UUID) (uuid.UUID, error),
	keep func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id, fileID uuid.UUID) error,
) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		ctx, p := r.Context(), authorization.FromContext(r.Context())
		var societyID uuid.UUID
		if err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) (err error) {
			societyID, err = check(ctx, q, p, id)
			return err
		}); err != nil {
			return err
		}
		up, err := Receive(w, r)
		if err != nil {
			return err
		}
		if photo {
			if up, err = up.Photo(ctx); err != nil {
				return err
			}
		}
		// The upload may take a while, so no transaction is open during it.
		row, err := up.Save(ctx, s.store, p, societyID)
		if err != nil {
			return err
		}
		if err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
			if _, err := check(ctx, q, p, id); err != nil {
				return err
			}
			if _, err := q.CreateFile(ctx, row); err != nil {
				return err
			}
			return keep(ctx, q, p, id, row.ID)
		}); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
}

// Fetch answers with a link to the file that find returns, once the reader may have it. Find also records
// that they did, where that matters.
func (s Shelf) Fetch(rec endpoint.Record, find func(context.Context, *dbgen.Queries, *authorization.Principal, uuid.UUID) (*uuid.UUID, error)) httpx.HandlerFunc {
	return endpoint.Get(rec, func(ctx context.Context, p *authorization.Principal, id uuid.UUID) (Download, error) {
		var file dbgen.DocumentsFile
		if err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
			fileID, err := find(ctx, q, p, id)
			if err != nil {
				return err
			}
			if fileID == nil {
				return errNoFile
			}
			file, err = q.GetFile(ctx, *fileID)
			return err
		}); err != nil {
			return Download{}, err
		}
		return Open(ctx, s.store, file)
	})
}
