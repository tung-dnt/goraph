package mem008

import "database/sql"

// FalsePositive reads one row with QueryRow, which reports its error from Scan.
func FalsePositive(db *sql.DB) (int, error) {
	var n int
	err := db.QueryRow("select 1").Scan(&n)
	return n, err
}
