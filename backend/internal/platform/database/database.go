// Package database opens transactions that are bound to one tenant, or explicitly to none.
package database

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/tracing"
)

type DB struct{ pool *pgxpool.Pool }

func Open(ctx context.Context, url string) (*DB, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	cfg.ConnConfig.Tracer = tracing.Queries{}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	return &DB{pool: pool}, nil
}

// Stats are about the connections of this program.
func (d *DB) Stats() *pgxpool.Stat { return d.pool.Stat() }

func (d *DB) Close()                         { d.pool.Close() }
func (d *DB) Ping(ctx context.Context) error { return d.pool.Ping(ctx) }

// TenantTx runs fn in a transaction that can see only the given tenant's rows.
func (d *DB) TenantTx(ctx context.Context, tenantID uuid.UUID, fn func(*dbgen.Queries) error) error {
	if tenantID == uuid.Nil {
		return errors.New("tenant transaction without a tenant")
	}
	return d.tx(ctx, "tenant", tenantID.String(), fn)
}

// SystemTx runs fn in a transaction that can see every tenant. It is reserved for authentication,
// platform administration and the worker; tests/contract_test.go holds the list of callers.
func (d *DB) SystemTx(ctx context.Context, fn func(*dbgen.Queries) error) error {
	return d.tx(ctx, "system", "", fn)
}

func (d *DB) tx(ctx context.Context, scope, tenantID string, fn func(*dbgen.Queries) error) error {
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		// Local to the transaction, so a pooled connection never carries a tenant to its next user.
		if _, err := tx.Exec(ctx, `SELECT set_config('app.scope', $1, true), set_config('app.tenant_id', $2, true)`,
			scope, tenantID); err != nil {
			return fmt.Errorf("set transaction scope: %w", err)
		}
		return fn(dbgen.New(tx))
	})
}

// IsNoRows reports that a :one query matched nothing.
func IsNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// IsUniqueViolation reports that a row with the same unique value exists.
func IsUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// Violated returns the name of the constraint that refused a change, or "" for any other error. It
// covers unique, exclusion, check and foreign key constraints.
func Violated(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && strings.HasPrefix(pgErr.Code, "23") {
		return pgErr.ConstraintName
	}
	return ""
}
