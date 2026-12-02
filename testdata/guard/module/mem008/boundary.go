package mem008

import "database/sql"

// Boundary returns the rows without iterating them, so there is no loop error to check yet.
func Boundary(db *sql.DB) (*sql.Rows, error) {
	return db.Query("select 1")
}
