// Package endpoint turns service methods into HTTP handlers, for the shapes that most endpoints share.
package endpoint

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

// Record names the path parameter that holds a record's ID, and the record in words.
type Record struct{ Param, What string }

func (rec Record) of(r *http.Request) (*authorization.Principal, uuid.UUID, error) {
	id, err := httpx.PathID(r, rec.Param, rec.What)
	return authorization.FromContext(r.Context()), id, err
}

// Get answers with what fn returns for the record.
func Get[T any](rec Record, fn func(context.Context, *authorization.Principal, uuid.UUID) (T, error)) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		p, id, err := rec.of(r)
		if err != nil {
			return err
		}
		out, err := fn(r.Context(), p, id)
		if err != nil {
			return err
		}
		return httpx.OK(w, r, http.StatusOK, out)
	}
}

// Page answers with one page of a list that belongs to the record, newest first.
func Page[T any](rec Record, fn func(context.Context, *authorization.Principal, uuid.UUID, httpx.Cursor) (httpx.PageOf[T], error)) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		p, id, err := rec.of(r)
		if err != nil {
			return err
		}
		c, err := httpx.ParseCursor(r)
		if err != nil {
			return err
		}
		page, err := fn(r.Context(), p, id, c)
		if err != nil {
			return err
		}
		return httpx.Page(w, r, page)
	}
}

// Change sends the body to fn and answers with the changed record.
func Change[In, T any](rec Record, fn func(context.Context, *authorization.Principal, uuid.UUID, In) (T, error)) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		return withBody(w, r, rec, http.StatusOK, fn)
	}
}

// Make sends the body to fn and answers with what it made, for records that come with more than an ID.
func Make[In, T any](rec Record, fn func(context.Context, *authorization.Principal, uuid.UUID, In) (T, error)) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		return withBody(w, r, rec, http.StatusCreated, fn)
	}
}

// Create sends the body to fn and answers with the ID of what it created.
func Create[In any](rec Record, fn func(context.Context, *authorization.Principal, uuid.UUID, In) (uuid.UUID, error)) httpx.HandlerFunc {
	return CreateOnce(rec, func(ctx context.Context, p *authorization.Principal, id uuid.UUID, in In, _ string) (uuid.UUID, error) {
		return fn(ctx, p, id, in)
	})
}

// CreateOnce is Create for records that nothing else keeps from being created twice. It also passes on
// the idempotency key.
func CreateOnce[In any](rec Record, fn func(ctx context.Context, p *authorization.Principal, id uuid.UUID, in In, key string) (uuid.UUID, error)) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		return withBody(w, r, rec, http.StatusCreated,
			func(ctx context.Context, p *authorization.Principal, id uuid.UUID, in In) (authorization.Created, error) {
				created, err := fn(ctx, p, id, in, r.Header.Get("Idempotency-Key"))
				return authorization.Created{ID: created}, err
			})
	}
}

// Act sends the body to fn and answers without content.
func Act[In any](rec Record, fn func(context.Context, *authorization.Principal, uuid.UUID, In) error) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		p, id, err := rec.of(r)
		if err != nil {
			return err
		}
		in, err := httpx.Decode[In](w, r)
		if err != nil {
			return err
		}
		if err := fn(r.Context(), p, id, in); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
}

// Do is Act for an action that needs no body.
func Do(rec Record, fn func(context.Context, *authorization.Principal, uuid.UUID) error) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		p, id, err := rec.of(r)
		if err != nil {
			return err
		}
		if err := fn(r.Context(), p, id); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
}

func withBody[In, T any](w http.ResponseWriter, r *http.Request, rec Record, status int,
	fn func(context.Context, *authorization.Principal, uuid.UUID, In) (T, error),
) error {
	p, id, err := rec.of(r)
	if err != nil {
		return err
	}
	in, err := httpx.Decode[In](w, r)
	if err != nil {
		return err
	}
	out, err := fn(r.Context(), p, id, in)
	if err != nil {
		return err
	}
	return httpx.OK(w, r, status, out)
}

// Mine answers with what fn returns for the signed-in person.
func Mine[T any](fn func(context.Context, *authorization.Principal) (T, error)) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		out, err := fn(r.Context(), authorization.FromContext(r.Context()))
		if err != nil {
			return err
		}
		return httpx.OK(w, r, http.StatusOK, out)
	}
}

// MineCreate is Create for a record that belongs to nothing else.
func MineCreate[In any](fn func(context.Context, *authorization.Principal, In) (uuid.UUID, error)) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		in, err := httpx.Decode[In](w, r)
		if err != nil {
			return err
		}
		id, err := fn(r.Context(), authorization.FromContext(r.Context()), in)
		if err != nil {
			return err
		}
		return httpx.OK(w, r, http.StatusCreated, authorization.Created{ID: id})
	}
}

// MineAct is Act for something of the signed-in person.
func MineAct[In any](fn func(context.Context, *authorization.Principal, In) error) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		in, err := httpx.Decode[In](w, r)
		if err != nil {
			return err
		}
		if err := fn(r.Context(), authorization.FromContext(r.Context()), in); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
}

// MineDo is MineAct for an action that needs no body.
func MineDo(fn func(context.Context, *authorization.Principal) error) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		if err := fn(r.Context(), authorization.FromContext(r.Context())); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
}
