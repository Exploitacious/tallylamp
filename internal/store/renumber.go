package store

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Everything that is kept by the number of a row, not by the name of a thing. one is set where a
// row can stand only once.
var numbered = []struct {
	table string
	one   bool
}{
	{"facts", true}, {"quality", true}, {"outcomes", true}, {"regroups", true}, {"files", true}, {"picked", false}, {"progress", false},
}

// Renumber takes what is kept by the numbers of rows along to their new ones: what copies hold
// and how they played, the copies people picked, an adult's corrections, and the rows behind
// everything that was saved, by which a key is followed later (Reconcile). What is known about
// the new number already stays.
func (s *Store) Renumber(ctx context.Context, moves map[model.SourceID]model.SourceID) error {
	if len(moves) == 0 {
		return nil
	}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		for _, t := range numbered {
			had, err := column(ctx, tx, "SELECT DISTINCT source FROM "+t.table)
			if err != nil {
				return err
			}
			for _, from := range had {
				to, ok := moves[model.SourceID(from)]
				if !ok {
					continue
				}
				if _, err := tx.ExecContext(ctx, "UPDATE OR IGNORE "+t.table+" SET source = ? WHERE source = ?", string(to), from); err != nil {
					return fmt.Errorf("store: another number in %s: %w", t.table, err)
				}
				if t.one {
					if _, err := tx.ExecContext(ctx, "DELETE FROM "+t.table+" WHERE source = ?", from); err != nil {
						return fmt.Errorf("store: another number in %s: %w", t.table, err)
					}
				}
			}
		}
		tables := []string{"history", "saved_programs"}
		for _, t := range keyed {
			tables = append(tables, t.table)
		}
		for _, t := range tables {
			had, err := column(ctx, tx, "SELECT DISTINCT snap FROM "+t)
			if err != nil {
				return err
			}
			for _, body := range had {
				sn, err := decodeSnap(body)
				if err != nil {
					return fmt.Errorf("store: another number in %s: %w", t, err)
				}
				if !slices.ContainsFunc(sn.Sources, func(src model.SourceID) bool { _, ok := moves[src]; return ok }) {
					continue
				}
				for i, src := range sn.Sources {
					if to, ok := moves[src]; ok {
						sn.Sources[i] = to
					}
				}
				now, err := encodeSnap(sn)
				if err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, "UPDATE "+t+" SET snap = ? WHERE snap = ?", now, body); err != nil {
					return fmt.Errorf("store: another number in %s: %w", t, err)
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.touchAll()
	return nil
}

// column reads one column whole: a transaction has one connection, which cannot write
// while it is being read from.
func column(ctx context.Context, tx *sql.Tx, q string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	return out, nil
}
