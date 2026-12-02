package queries

// Store is the cache of this package: its SaveBalance is not the ledger's.
type Store struct{ last int }

// SaveBalance remembers a value.
func (s *Store) SaveBalance(v int) { s.last = v }

// Balance remembers what it answers.
func Balance(s *Store, v int) int {
	s.SaveBalance(v)
	return s.last
}
