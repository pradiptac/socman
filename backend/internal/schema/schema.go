// Package schema applies the embedded migrations.
package schema

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5" // Registers the pgx5 scheme.
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"github.com/pradiptac/socman/backend/migrations"
)

// Open connects as the owner of the schema. Close the result when done.
func Open(url string) (*migrate.Migrate, error) {
	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return nil, err
	}
	_, rest, ok := strings.Cut(url, "://")
	if !ok {
		return nil, errors.New("the database address must be a URL")
	}
	m, err := migrate.NewWithSourceInstance("iofs", source, "pgx5://"+rest)
	if err != nil {
		return nil, fmt.Errorf("open schema: %w", err)
	}
	return m, nil
}

// Up applies every pending migration. Being up to date is not an error.
func Up(url string) error {
	m, err := Open(url)
	if err != nil {
		return err
	}
	err = m.Up()
	if errors.Is(err, migrate.ErrNoChange) {
		err = nil
	}
	sourceErr, dbErr := m.Close()
	return errors.Join(err, sourceErr, dbErr)
}

// Latest is the version that a database has after every migration of this release.
func Latest() (int, error) {
	files, err := fs.Glob(migrations.FS, "*.up.sql")
	if err != nil || len(files) == 0 {
		return 0, errors.Join(err, errors.New("this build has no migrations"))
	}
	number, _, _ := strings.Cut(slices.Max(files), "_")
	return strconv.Atoi(number)
}
