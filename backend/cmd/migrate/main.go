// Command migrate manages the database: schema, first platform administrator and development data.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/golang-migrate/migrate/v4"

	"github.com/pradiptac/socman/backend/internal/auditcopy"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/datacheck"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/devseed"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/identity"
	"github.com/pradiptac/socman/backend/internal/installation"
	"github.com/pradiptac/socman/backend/internal/platform/config"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/schema"
)

const usage = `Usage: migrate <command>

  up                      Apply every pending migration
  down [n]                Reverse the last n migrations (default 1; refused in production)
  version                 Show the current schema version
  platform-user           Make someone platform staff and email them an invitation
      -email a@b.c -name "Full Name" [-role platform_super_admin]
  dedicate -modules a,b   Make a new installation that of one customer, with the parts in their agreement
  manifest                Show which software runs here and which parts it has, as JSON
  audit-check             Compare the locked copies of the audit trail with the database
  check                   Look whether records and files are complete and agree, for example after a restore
  seed                    Add invented development data (refused in production)
  trial                   Fill a trial (TRIAL=yes) with invented data, and print a new password for each
                          person in it. Again: only new passwords

up, down, version, dedicate and manifest use MIGRATION_DATABASE_URL, the login that owns the schema.
`

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return errors.New("no command given")
	}
	switch args[0] {
	case "up", "down", "version":
		return migrateSchema(args)
	case "platform-user", "seed", "trial":
		return people(ctx, args)
	case "audit-check":
		return checkAudit(ctx)
	case "check":
		return checkData(ctx)
	case "dedicate", "manifest":
		return install(ctx, args)
	default:
		fmt.Fprint(os.Stderr, usage)
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func migrateSchema(args []string) (err error) {
	url := os.Getenv("MIGRATION_DATABASE_URL")
	if url == "" {
		return errors.New("MIGRATION_DATABASE_URL is not set")
	}
	if args[0] == "up" {
		if err := schema.Up(url); err != nil {
			return err
		}
	}
	m, err := schema.Open(url)
	if err != nil {
		return err
	}
	defer func() {
		sourceErr, dbErr := m.Close()
		err = errors.Join(err, sourceErr, dbErr)
	}()
	if args[0] == "down" {
		if os.Getenv("APP_ENV") == "production" {
			return errors.New("down is refused in production: write a forward migration instead")
		}
		n := 1
		if len(args) > 1 {
			if n, err = strconv.Atoi(args[1]); err != nil || n < 1 {
				return errors.New("down needs a positive number")
			}
		}
		if err := m.Steps(-n); err != nil {
			return err
		}
	}
	version, dirty, err := m.Version()
	if errors.Is(err, migrate.ErrNilVersion) {
		fmt.Println("schema version: none")
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Printf("schema version: %d\n", version)
	if dirty {
		return errors.New("the last migration failed part-way; see docs/runbooks/migrations.md")
	}
	return nil
}

// install says what this installation is, or changes it.
func install(ctx context.Context, args []string) error {
	// The login of the API may read this but not change it.
	url := os.Getenv("MIGRATION_DATABASE_URL")
	if url == "" {
		return errors.New("MIGRATION_DATABASE_URL is not set")
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	modules := flags.String("modules", "", "parts, with commas between them")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	db, err := database.Open(ctx, url)
	if err != nil {
		return err
	}
	defer db.Close()
	var here installation.Manifest
	if err := db.SystemTx(ctx, func(q *dbgen.Queries) (err error) {
		if args[0] == "dedicate" {
			if err := installation.Dedicate(ctx, q, strings.FieldsFunc(*modules, func(r rune) bool { return r == ',' || r == ' ' })); err != nil {
				return err
			}
		}
		here, err = installation.Describe(ctx, q)
		return err
	}); err != nil {
		return err
	}
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	return out.Encode(here)
}

// checkAudit says whether somebody changed the audit trail after it was copied.
func checkAudit(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	copies, err := auditcopy.New(db, cfg.AuditStorage, slog.Default())
	if err != nil {
		return err
	}
	report, err := copies.Check(ctx)
	if err != nil {
		return err
	}
	for _, p := range report.Problems {
		fmt.Println(p)
	}
	fmt.Printf("%d days with %d events, up to %s\n", report.Days, report.Events, report.Until)
	if n := len(report.Problems); n > 0 {
		return fmt.Errorf("the copies and the database differ in %d places; see docs/runbooks/incident-response.md", n)
	}
	return nil
}

// checkData says whether the records and files are complete and agree with each other.
func checkData(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	files, err := document.NewS3(document.S3Config(cfg.Storage))
	if err != nil {
		return err
	}
	report, err := datacheck.Check(ctx, db, files)
	if err != nil {
		return err
	}
	for _, p := range report.Problems {
		fmt.Println(p)
	}
	fmt.Printf("looked at %d files; the newest record is from %s\n", report.Files, report.Newest.UTC().Format(time.RFC3339))
	if len(report.Problems) > 0 {
		return errors.New("the data is not as it must be; see docs/runbooks/disaster-recovery.md")
	}
	return nil
}

func people(ctx context.Context, args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	hasher, err := secure.NewHasher(secure.DefaultParams)
	if err != nil {
		return err
	}
	box, err := secure.NewBox(cfg.EncryptionKey)
	if err != nil {
		return err
	}
	members := authorization.NewService(db, identity.NewService(db, hasher, box, cfg.PublicURL))

	if args[0] == "trial" {
		if !cfg.Trial {
			return errors.New("this is no trial: TRIAL is not set to yes")
		}
		files, err := document.NewS3(document.S3Config(cfg.Storage))
		if err != nil {
			return err
		}
		logins, err := devseed.Trial(ctx, db, members, hasher, files)
		for _, l := range logins {
			fmt.Printf("%-32s %-24s %s\n", l.Email, l.Name, l.Password)
		}
		return err
	}
	if args[0] == "seed" {
		if cfg.Env != "development" && cfg.Env != "test" {
			return errors.New("seed is refused outside development")
		}
		files, err := document.NewS3(document.S3Config(cfg.Storage))
		if err != nil {
			return err
		}
		if err := devseed.Run(ctx, db, members, hasher, files, devseed.Password); err != nil {
			return err
		}
		fmt.Printf("development data is in place; every seeded person's password is %q\n", devseed.Password)
		return nil
	}

	flags := flag.NewFlagSet("platform-user", flag.ContinueOnError)
	email := flags.String("email", "", "email address")
	name := flags.String("name", "", "full name")
	role := flags.String("role", "platform_super_admin", "platform role")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if err := db.SystemTx(ctx, func(q *dbgen.Queries) error {
		_, err := members.GrantPlatformRole(ctx, q, *email, *name, *role)
		return err
	}); err != nil {
		return err
	}
	fmt.Println("done; the worker sends an invitation if this person has no password yet")
	return nil
}
