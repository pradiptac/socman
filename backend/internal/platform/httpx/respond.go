// Package httpx holds the API's request and response conventions.
package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/reqctx"
)

const maxBody = 1 << 20

type meta struct {
	RequestID  string `json:"request_id"`
	NextCursor string `json:"next_cursor,omitempty"`
}

type envelope struct {
	Data any  `json:"data"`
	Meta meta `json:"meta"`
}

// OK writes a successful response.
func OK(w http.ResponseWriter, r *http.Request, status int, data any) error {
	return write(w, status, envelope{Data: data, Meta: meta{RequestID: reqctx.From(r.Context()).RequestID}})
}

// Page writes a list and the cursor of the next page, which is empty on the last one.
func Page[T any](w http.ResponseWriter, r *http.Request, p PageOf[T]) error {
	return write(w, http.StatusOK, envelope{
		Data: p.Items,
		Meta: meta{RequestID: reqctx.From(r.Context()).RequestID, NextCursor: p.NextCursor},
	})
}

func write(w http.ResponseWriter, status int, body any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(b) // The client is gone; there is no one left to tell.
	return nil
}

// Fail writes an error. Anything that is not an *apperr.Error is logged and hidden from the client.
func Fail(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	var e *apperr.Error
	if !errors.As(err, &e) {
		log.ErrorContext(r.Context(), "request failed", "error", err, "method", r.Method, "path", r.URL.Path)
		e = apperr.New(http.StatusInternalServerError, "INTERNAL", "Something went wrong on our side. Try again.")
	}
	details := e.Details
	if details == nil {
		details = []apperr.Detail{}
	}
	_ = write(w, e.Status, map[string]any{"error": map[string]any{
		"code": e.Code, "message": e.Message, "details": details,
		"request_id": reqctx.From(r.Context()).RequestID,
	}})
}

// Decode reads exactly one JSON object and rejects fields the endpoint does not know.
func Decode[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var v T
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return v, apperr.New(http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", "The request is too large.")
		}
		return v, apperr.BadRequest("The request body is not valid JSON for this endpoint.")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return v, apperr.BadRequest("The request body must hold a single JSON object.")
	}
	return v, nil
}
