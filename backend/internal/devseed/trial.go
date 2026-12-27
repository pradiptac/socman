package devseed

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
)

// Login is what an invented person signs in with. The password is shown once and stored nowhere.
type Login struct{ Email, Name, Password string }

// Trial fills an empty installation on the internet with the same invented data, but gives everybody a secret
// password of their own. When the data is there already it only makes new passwords.
func Trial(ctx context.Context, db *database.DB, members *authorization.Service, hasher *secure.Hasher, files document.Store) ([]Login, error) {
	var filled bool
	if err := db.SystemTx(ctx, func(q *dbgen.Queries) error {
		accounts, err := q.ListAllTenants(ctx)
		if err != nil || len(accounts) == 0 {
			return err
		}
		filled = true
		if _, err := q.GetUserByEmail(ctx, "lakeview.admin@example.com"); database.IsNoRows(err) {
			return errors.New("there are accounts here that do not belong to a trial")
		} else if err != nil {
			return err
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if !filled {
		// Nobody learns this one.
		if err := Run(ctx, db, members, hasher, files, rand.Text()); err != nil {
			return nil, err
		}
	}
	var out []Login
	err := db.SystemTx(ctx, func(q *dbgen.Queries) error {
		people, err := q.ListInventedPeople(ctx)
		if err != nil {
			return err
		}
		for _, p := range people {
			l := Login{Email: p.Email, Name: p.DisplayName, Password: password()}
			hash, err := hasher.Hash(ctx, l.Password)
			if err != nil {
				return err
			}
			if err := q.SetPassword(ctx, dbgen.SetPasswordParams{UserID: p.ID, PasswordHash: hash}); err != nil {
				return err
			}
			out = append(out, l)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// password is one that people can type from paper: 60 bits, without letters and digits that look alike.
func password() string {
	t := strings.ToLower(rand.Text())
	return t[:4] + "-" + t[4:8] + "-" + t[8:12]
}
