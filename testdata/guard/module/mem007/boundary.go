package mem007

import "database/sql"

// Boundary returns the rows, so the caller owns closing them and sqlclosecheck does not follow them.
func Boundary(db *sql.DB) (*sql.Rows, error) {
	return db.Query("select 1")
}
