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

// defaultConnections is for one program. All programs together must stay below max_connections of PostgreSQL.
// Add pool_max_conns=… to DATABASE_URL to change it.
const defaultConnections = 12

type DB struct{ pool *pgxpool.Pool }

func Open(ctx context.Context, url string) (*DB, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	// The library would take one for each processor, and a few slow reports would then hold up everybody.
	if !strings.Contains(url, "pool_max_conns") {
		cfg.MaxConns = defaultConnections
	}
	// PostgreSQL would spend a second on compiling a query that then takes a hundredth of one, and give several
	// processors to one report while everybody else waits.
	for name, value := range map[string]string{"jit": "off", "max_parallel_workers_per_gather": "0"} {
		if _, set := cfg.ConnConfig.RuntimeParams[name]; !set {
			cfg.ConnConfig.RuntimeParams[name] = value
		}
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
	return d.tx(ctx, "tenant", tenantID.String(), "auto", fn)
}

// SystemTx runs fn in a transaction that can see every tenant. It is reserved for authentication,
// platform administration and the worker; tests/contract_test.go holds the list of callers.
func (d *DB) SystemTx(ctx context.Context, fn func(*dbgen.Queries) error) error {
	return d.tx(ctx, "system", "", "auto", fn)
}

// SystemLookupTx is a SystemTx for the few questions that come with every request. PostgreSQL makes one plan
// for each and keeps it: planning these takes ten times as long as answering them.
func (d *DB) SystemLookupTx(ctx context.Context, fn func(*dbgen.Queries) error) error {
	return d.tx(ctx, "system", "", "force_generic_plan", fn)
}

func (d *DB) tx(ctx context.Context, scope, tenantID, plans string, fn func(*dbgen.Queries) error) error {
	// Local to the transaction, so a pooled connection never carries a tenant to its next user. It goes out together
	// with BEGIN, which saves one trip to the database. None of the values comes from a request: a tenant is a UUID.
	begin := fmt.Sprintf(`BEGIN; SELECT set_config('app.scope', '%s', true), set_config('app.tenant_id', '%s', true),
		set_config('plan_cache_mode', '%s', true)`, scope, tenantID, plans)
	return pgx.BeginTxFunc(ctx, d.pool, pgx.TxOptions{BeginQuery: begin}, func(tx pgx.Tx) error {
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
