package mem008

import "database/sql"

// Positive loops over the rows and never checks rows.Err.
func Positive(db *sql.DB) (int, error) {
	rows, err := db.Query("select 1")
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()
	n := 0
	for rows.Next() {
		n++
	}
	return n, nil
}
