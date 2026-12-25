// Package idempotency makes a retried request return the first answer instead of acting twice.
package idempotency

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
)

const maxKey = 200

// Request identifies one attempt. An empty Key turns the protection off.
type Request struct {
	Key       string
	Operation string
	TenantID  *uuid.UUID
	ActorID   uuid.UUID
	Input     any
}

// Do runs fn inside the caller's transaction, so the stored answer and the work commit together. When
// the key was already used for the same input, it returns the stored answer without calling fn.
func Do[T any](ctx context.Context, q *dbgen.Queries, req Request, fn func() (T, error)) (T, error) {
	var zero T
	if req.Key == "" {
		return fn()
	}
	if len(req.Key) > maxKey {
		return zero, apperr.BadRequest("Idempotency-Key is too long.")
	}
	input, err := json.Marshal(req.Input)
	if err != nil {
		return zero, err
	}
	hash := sha256.Sum256(input)

	claimed, err := q.ClaimIdempotencyKey(ctx, dbgen.ClaimIdempotencyKeyParams{
		TenantID:    req.TenantID,
		ActorUserID: req.ActorID, Operation: req.Operation, Key: req.Key, RequestHash: hash[:],
	})
	if err != nil {
		return zero, err
	}
	if claimed == 0 {
		stored, err := q.GetIdempotentResponse(ctx, dbgen.GetIdempotentResponseParams{
			TenantID:    req.TenantID,
			ActorUserID: req.ActorID, Operation: req.Operation, Key: req.Key,
		})
		if err != nil {
			return zero, err
		}
		if !bytes.Equal(stored.RequestHash, hash[:]) {
			return zero, apperr.New(http.StatusUnprocessableEntity, "IDEMPOTENCY_KEY_REUSED",
				"This Idempotency-Key was already used for a different request.")
		}
		var result T
		return result, json.Unmarshal(stored.ResponseBody, &result)
	}

	result, err := fn()
	if err != nil {
		return zero, err
	}
	body, err := json.Marshal(result)
	if err != nil {
		return zero, err
	}
	return result, q.SaveIdempotentResponse(ctx, dbgen.SaveIdempotentResponseParams{
		ResponseBody: body, TenantID: req.TenantID, ActorUserID: req.ActorID,
		Operation: req.Operation, Key: req.Key,
	})
}
