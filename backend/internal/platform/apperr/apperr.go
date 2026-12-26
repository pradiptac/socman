// Package apperr defines the errors that services return and the API reports.
package apperr

import (
	"errors"
	"net/http"
)

// Detail points at one invalid field.
type Detail struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Error carries a stable code for clients and a message that is safe to show.
type Error struct {
	Status  int
	Code    string
	Message string
	Details []Detail
	// Denied is the permission that was refused, for the audit trail.
	Denied string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Is matches on the code, so errors.Is(err, apperr.NotFound("x")) works across messages.
func (e *Error) Is(target error) bool {
	var t *Error
	return errors.As(target, &t) && t.Code == e.Code
}

// Refused reports whether a rule said no, rather than something having failed.
func Refused(err error) bool {
	var e *Error
	return errors.As(err, &e)
}

func New(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

func Invalid(details ...Detail) *Error {
	return &Error{
		Status: http.StatusUnprocessableEntity, Code: "VALIDATION_FAILED",
		Message: "Check the highlighted fields.", Details: details,
	}
}

// Under puts what is wrong with one part of a request below the name of that part.
func Under(err error, prefix string) error {
	var e *Error
	if !errors.As(err, &e) || len(e.Details) == 0 {
		return err
	}
	out := *e
	out.Details = make([]Detail, len(e.Details))
	for i, d := range e.Details {
		out.Details[i] = Detail{prefix + d.Field, d.Message}
	}
	return &out
}

func BadRequest(message string) *Error {
	return New(http.StatusBadRequest, "BAD_REQUEST", message)
}

func Unauthenticated() *Error {
	return New(http.StatusUnauthorized, "UNAUTHENTICATED", "Sign in to continue.")
}

func Forbidden(permission string) *Error {
	return &Error{
		Status: http.StatusForbidden, Code: "FORBIDDEN",
		Message: "You do not have permission to do this.", Denied: permission,
	}
}

func MFARequired(permission string) *Error {
	return &Error{
		Status: http.StatusForbidden, Code: "MFA_REQUIRED",
		Message: "Your role needs two-step verification. Set it up or enter a code to continue.", Denied: permission,
	}
}

// NotFound is also returned for records outside the caller's scope, so that their existence stays hidden.
func NotFound(what string) *Error {
	return New(http.StatusNotFound, "NOT_FOUND", "This "+what+" does not exist or you cannot see it.")
}

func Conflict(code, message string) *Error { return New(http.StatusConflict, code, message) }

func StaleVersion() *Error {
	return Conflict("STALE_VERSION", "Someone else changed this record. Reload it and try again.")
}

func TooManyAttempts() *Error {
	return New(http.StatusTooManyRequests, "TOO_MANY_ATTEMPTS", "Too many attempts. Wait 15 minutes and try again.")
}
