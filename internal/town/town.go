package town

import (
	"database/sql"
	"errors"
)

var ErrInvalidTheme = errors.New("invalid theme")

// ReplaceSnapshotAndThemes atomically replaces Town snapshot and theme rows.
// Invalid themes return ErrInvalidTheme and leave both snapshot and prior themes unchanged.
func ReplaceSnapshotAndThemes(db *sql.DB, regionCode, weekStart, snapshotSQL string, snapshotArgs []any, themesSQL []string, themeArgs [][]any) error {
	if len(themesSQL) != len(themeArgs) {
		return ErrInvalidTheme
	}
	for _, args := range themeArgs {
		if len(args) == 0 {
			return ErrInvalidTheme
		}
	}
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
	if _, err := tx.Exec(`DELETE FROM town.weekly_themes WHERE region_code = $1 AND week_start = $2`, regionCode, weekStart); err != nil {
		return err
	}
	for i, statement := range themesSQL {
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
