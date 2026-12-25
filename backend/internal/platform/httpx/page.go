package httpx

import (
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/platform/apperr"
)

const (
	defaultLimit = 50
	maxLimit     = 200
)

// Cursor marks a position in a list ordered newest first.
type Cursor struct {
	BeforeAt time.Time
	BeforeID uuid.UUID
	Limit    int
}

// Fetch is one more than the page size: the extra row shows that another page follows.
func (c Cursor) Fetch() int32 { return int32(c.Limit) + 1 } //nolint:gosec // Limit is at most maxLimit.

type PageOf[T any] struct {
	Items      []T
	NextCursor string
}

func ParseCursor(r *http.Request) (Cursor, error) {
	c := Cursor{BeforeAt: time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC), BeforeID: uuid.Max, Limit: defaultLimit}
	q := r.URL.Query()
	if s := q.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > maxLimit {
			return c, apperr.BadRequest("limit must be between 1 and 200.")
		}
		c.Limit = n
	}
	if s := q.Get("cursor"); s != "" {
		bad := apperr.BadRequest("This cursor is not valid.")
		raw, err := base64.RawURLEncoding.DecodeString(s)
		if err != nil {
			return c, bad
		}
		at, id, ok := strings.Cut(string(raw), "|")
		if !ok {
			return c, bad
		}
		if c.BeforeAt, err = time.Parse(time.RFC3339Nano, at); err != nil {
			return c, bad
		}
		if c.BeforeID, err = uuid.Parse(id); err != nil {
			return c, bad
		}
	}
	return c, nil
}

// NewPage trims the extra row and converts the rest. position returns a row's sort key.
func NewPage[R, T any](rows []R, c Cursor, position func(R) (time.Time, uuid.UUID), convert func(R) T) PageOf[T] {
	var next string
	if len(rows) > c.Limit {
		rows = rows[:c.Limit]
		at, id := position(rows[len(rows)-1])
		next = base64.RawURLEncoding.EncodeToString([]byte(at.UTC().Format(time.RFC3339Nano) + "|" + id.String()))
	}
	items := make([]T, len(rows))
	for i, row := range rows {
		items[i] = convert(row)
	}
	return PageOf[T]{Items: items, NextCursor: next}
}

// PathID reads a UUID from the path. A malformed one cannot name anything, so it is reported as missing.
func PathID(r *http.Request, name, what string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		return uuid.Nil, apperr.NotFound(what)
	}
	return id, nil
}
