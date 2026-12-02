package mem007

import "database/sql"

// FalsePositive uses QueryRow, whose Row closes itself in Scan.
func FalsePositive(db *sql.DB) (int, error) {
	var n int
	err := db.QueryRow("select 1").Scan(&n)
	return n, err
}
