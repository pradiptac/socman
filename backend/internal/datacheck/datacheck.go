// Package datacheck looks whether the records agree with each other and with the stored files. It changes
// nothing. It is for after a restore, and for any day on which somebody doubts.
package datacheck

import (
	"context"
	"fmt"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/platform/database"
)

const atOnce = 16 // Files that are asked for at the same time.

// Report lists what is wrong in words. Newest is the last thing that was recorded.
type Report struct {
	Problems []string
	Files    int
	Newest   time.Time
}

func Check(ctx context.Context, db *database.DB, files document.Store) (Report, error) {
	var out Report
	// Unreachable storage is one mistake, and not a thousand missing files.
	if err := files.Ping(ctx); err != nil {
		return out, err
	}
	if err := db.SystemTx(ctx, func(q *dbgen.Queries) (err error) {
		found, err := q.CheckData(ctx)
		if err != nil {
			return err
		}
		for _, f := range found {
			if f.Found > 0 {
				out.Problems = append(out.Problems, fmt.Sprintf("%s: %d", f.Problem, f.Found))
			}
		}
		out.Newest, err = q.NewestRecord(ctx)
		return err
	}); err != nil {
		return out, err
	}
	var missing, different int
	for after := ""; ; {
		var page []dbgen.ListStoredFilesRow
		if err := db.SystemTx(ctx, func(q *dbgen.Queries) (err error) {
			page, err = q.ListStoredFiles(ctx, after)
			return err
		}); err != nil {
			return out, err
		}
		if len(page) == 0 {
			break
		}
		after = page[len(page)-1].StorageKey
		out.Files += len(page)
		var mu sync.Mutex
		var g errgroup.Group
		g.SetLimit(atOnce)
		for _, f := range page {
			g.Go(func() error {
				size, err := files.Size(ctx, f.StorageKey)
				mu.Lock()
				defer mu.Unlock()
				switch {
				case err != nil:
					missing++
				case size != f.SizeBytes:
					different++
				}
				return ctx.Err()
			})
		}
		if err := g.Wait(); err != nil {
			return out, err
		}
	}
	for what, n := range map[string]int{"Files that are missing in the storage": missing, "Files that have another size than recorded": different} {
		if n > 0 {
			out.Problems = append(out.Problems, fmt.Sprintf("%s: %d", what, n))
		}
	}
	return out, nil
}
