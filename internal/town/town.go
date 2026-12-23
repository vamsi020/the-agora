package town

import (
	"database/sql"
	"errors"
)

var ErrInvalidTheme = errors.New("invalid theme")

// ReplaceSnapshotAndThemes atomically replaces Town snapshot and theme rows.
// Invalid themes return ErrInvalidTheme and leave both snapshot and prior themes unchanged.
func ReplaceSnapshotAndThemes(db *sql.DB, regionCode, weekStart, snapshotSQL string, snapshotArgs []any, themesSQL []string, themeArgs [][]any) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	if _, err := tx.Exec(snapshotSQL, snapshotArgs...); err != nil {
		return err
	}
	for i, statement := range themesSQL {
		if len(themeArgs[i]) == 0 {
			return ErrInvalidTheme
		}
		if _, err := tx.Exec(statement, themeArgs[i]...); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	committed = true
	return nil
}
