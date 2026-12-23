package module

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// validID is what a module's ID may be: lowercase letters and digits,
// starting with a letter, so that it can start a table's name as it is.
var validID = regexp.MustCompile(`^[a-z][a-z0-9]{0,30}$`)

// Check reports what is wrong with the modules of l, if anything: each
// needs an ID, unique, and a name, and its migrations touch its own tables
// only. Swarble checks them as it starts, and the tests of modules/ check
// them too, so that a mistake shows before it ships.
func Check(l List) error {
	seen := map[string]bool{}
	for _, m := range l {
		switch {
		case m == nil:
			return errors.New("a module is nil")
		case !validID.MatchString(m.ID):
			return fmt.Errorf("the module ID %q should be lowercase letters and digits, starting with a letter", m.ID)
		case seen[m.ID]:
			return fmt.Errorf("two modules have the ID %q", m.ID)
		case strings.TrimSpace(m.Name) == "":
			return fmt.Errorf("the module %s needs a name", m.ID)
		}
		seen[m.ID] = true
		for i, step := range m.Migrations {
			if err := checkMigration(m.ID, step); err != nil {
				return fmt.Errorf("the module %s, migration %d: %w", m.ID, i+1, err)
			}
		}
	}
	return nil
}

// sqlComment is a comment of SQL, to the end of its line.
var sqlComment = regexp.MustCompile(`--[^\n]*`)

// sqlTarget finds what a statement of SQL works on: the table, index, view
// or trigger it makes, changes, drops, writes or refers to.
var sqlTarget = regexp.MustCompile(`(?is)\b(?:` +
	`CREATE\s+(?:UNIQUE\s+|VIRTUAL\s+|TEMP\s+|TEMPORARY\s+)*(?:TABLE|INDEX|VIEW|TRIGGER)(?:\s+IF\s+NOT\s+EXISTS)?` +
	`|ALTER\s+TABLE|DROP\s+(?:TABLE|INDEX|VIEW|TRIGGER)(?:\s+IF\s+EXISTS)?` +
	`|INSERT\s+(?:OR\s+\w+\s+)?INTO|REPLACE\s+INTO|UPDATE(?:\s+OR\s+\w+)?|DELETE\s+FROM|REFERENCES` +
	`)\s+["` + "`" + `\[]?([A-Za-z_][A-Za-z0-9_]*)`)

// sqlOn finds the table an index or a trigger is on: CREATE INDEX x ON
// table (…), CREATE TRIGGER x AFTER INSERT ON table BEGIN …. A foreign
// key's ON DELETE has no table, and an upsert's ON CONFLICT isn't one.
var sqlOn = regexp.MustCompile(`(?is)\bON\s+["` + "`" + `\[]?([A-Za-z_][A-Za-z0-9_]*)["` + "`" + `\]]?\s*(?:\(|BEGIN\b|FOR\b|WHEN\b)`)

// checkMigration reports whether step, a migration of module id, touches
// anything but the module's own tables: whatever it makes, changes, writes
// or refers to is named id_..., and it sets no pragma, such as the
// database's user_version, which is Swarble's.
func checkMigration(id, step string) error {
	sql := sqlComment.ReplaceAllString(step, "")
	if regexp.MustCompile(`(?i)\bPRAGMA\b`).MatchString(sql) {
		return errors.New("a module's migration sets no pragma")
	}
	if regexp.MustCompile(`(?i)\bATTACH\b`).MatchString(sql) {
		return errors.New("a module's migration attaches no database")
	}
	prefix := id + "_"
	found := append(sqlTarget.FindAllStringSubmatch(sql, -1), sqlOn.FindAllStringSubmatch(sql, -1)...)
	for _, m := range found {
		name := m[1]
		switch strings.ToUpper(name) {
		case "SET", "ON", "OF", "CONFLICT":
			continue // an upsert's DO UPDATE SET and ON CONFLICT, a trigger's UPDATE OF and UPDATE ON
		}
		if !strings.HasPrefix(strings.ToLower(name), prefix) {
			return fmt.Errorf("%q isn't one of the module's tables: their names start with %s", name, prefix)
		}
	}
	return nil
}
