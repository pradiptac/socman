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
	c := Cursor{BeforeAt: time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC), BeforeID: uuid.Max}
	at, id, limit, err := position(r)
	if c.Limit = limit; err != nil || at == "" {
		return c, err
	}
	c.BeforeID = id
	if c.BeforeAt, err = time.Parse(time.RFC3339Nano, at); err != nil {
		return c, errBadCursor()
	}
	return c, nil
}

// NameCursor marks a position in a list ordered by name.
type NameCursor struct {
	AfterName string
	AfterID   uuid.UUID
	Limit     int
}

// Fetch is one more than the page size, as for Cursor.
func (c NameCursor) Fetch() int32 { return int32(c.Limit) + 1 } //nolint:gosec // Limit is at most maxLimit.

func ParseNameCursor(r *http.Request) (c NameCursor, err error) {
	c.AfterName, c.AfterID, c.Limit, err = position(r)
	return c, err
}

func errBadCursor() error { return apperr.BadRequest("This cursor is not valid.") }

// position reads the sort key and ID that a cursor holds. Both are empty on the first page.
func position(r *http.Request) (key string, id uuid.UUID, limit int, err error) {
	q := r.URL.Query()
	limit = defaultLimit
	if s := q.Get("limit"); s != "" {
		if limit, err = strconv.Atoi(s); err != nil || limit < 1 || limit > maxLimit {
			return "", id, limit, apperr.BadRequest("limit must be between 1 and 200.")
		}
	}
	s := q.Get("cursor")
	if s == "" {
		return "", id, limit, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return "", id, limit, errBadCursor()
	}
	// The key may hold the separator itself, so the last one counts.
	at := strings.LastIndex(string(raw), "|")
	if at < 1 {
		return "", id, limit, errBadCursor()
	}
	if id, err = uuid.ParseBytes(raw[at+1:]); err != nil {
		return "", id, limit, errBadCursor()
	}
	return string(raw[:at]), id, limit, nil
}

func encodePosition(key string, id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(key + "|" + id.String()))
}

// NewPage trims the extra row and converts the rest. position returns a row's sort key.
func NewPage[R, T any](rows []R, c Cursor, position func(R) (time.Time, uuid.UUID), convert func(R) T) PageOf[T] {
	return newPage(rows, c.Limit, func(r R) (string, uuid.UUID) {
		at, id := position(r)
		return at.UTC().Format(time.RFC3339Nano), id
	}, convert)
}

// NewNamePage is NewPage for a list ordered by name.
func NewNamePage[R, T any](rows []R, c NameCursor, position func(R) (string, uuid.UUID), convert func(R) T) PageOf[T] {
	return newPage(rows, c.Limit, position, convert)
}

func newPage[R, T any](rows []R, limit int, position func(R) (string, uuid.UUID), convert func(R) T) PageOf[T] {
	var next string
	if len(rows) > limit {
		rows = rows[:limit]
		next = encodePosition(position(rows[limit-1]))
	}
	return PageOf[T]{Items: Convert(rows, convert), NextCursor: next}
}

// Convert applies convert to every row. The result is never nil, so it is written as [] and not null.
func Convert[R, T any](rows []R, convert func(R) T) []T {
	out := make([]T, len(rows))
	for i, row := range rows {
		out[i] = convert(row)
	}
	return out
}

// PathID reads a UUID from the path. A malformed one cannot name anything, so it is reported as missing.
func PathID(r *http.Request, name, what string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		return uuid.Nil, apperr.NotFound(what)
	}
	return id, nil
}
