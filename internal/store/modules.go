package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
)

// Modules (see internal/module) keep their tables in this database, each
// named after its module (projects_tasks), and built by the module's own
// migrations, whose count module_schema keeps. Which modules are on is a
// setting: their IDs, in JSON. Every module is off until an admin turns it
// on.

// DB returns the database, for the modules' own tables.
func (s *Store) DB() *sql.DB { return s.db }

// MigrateModule runs the migrations of module id that the database hasn't
// had yet, in order, each in a transaction of its own, as migrate does
// Swarble's own.
func (s *Store) MigrateModule(ctx context.Context, id string, steps []string) error {
	var version int
	err := s.db.QueryRowContext(ctx, "SELECT version FROM module_schema WHERE module = ?", id).Scan(&version)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if version > len(steps) {
		return fmt.Errorf("the database has the tables of a newer version of the module (schema %d, this one knows %d)", version, len(steps))
	}
	for i := version; i < len(steps); i++ {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, steps[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO module_schema (module, version) VALUES (?, ?) ON CONFLICT (module) DO UPDATE SET version = excluded.version", id, i+1); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// moduleTables returns the tables of every module the database has had,
// whether Swarble still has it or not, for Reset.
func moduleTables(ctx context.Context, tx *sql.Tx) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT m.name FROM sqlite_master m JOIN module_schema s
		ON m.type = 'table' AND substr(m.name, 1, length(s.module) + 1) = s.module || '_' ORDER BY m.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		tables = append(tables, name)
	}
	return tables, rows.Err()
}

// ModulesOn returns the IDs of the modules an admin turned on.
func (s *Store) ModulesOn(ctx context.Context) ([]string, error) {
	value, err := s.setting(ctx, "modules_on")
	on := []string{}
	if err != nil || value == "" {
		return on, err
	}
	if json.Unmarshal([]byte(value), &on) != nil {
		return []string{}, nil // written by a newer Swarble: all off until it is saved again
	}
	return on, nil
}

// ModuleOn reports whether module id is on.
func (s *Store) ModuleOn(ctx context.Context, id string) (bool, error) {
	on, err := s.ModulesOn(ctx)
	return slices.Contains(on, id), err
}

// SetModuleOn turns module id on or off. Turning one off keeps its data.
func (s *Store) SetModuleOn(ctx context.Context, id string, on bool) error {
	list, err := s.ModulesOn(ctx)
	if err != nil {
		return err
	}
	list = slices.DeleteFunc(list, func(m string) bool { return m == id })
	if on {
		list = append(list, id)
	}
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return setSetting(ctx, s.db, "modules_on", string(data))
}
