package store

// Store is what an SDK would be: the ledger of balances.
type Store struct{ balances map[string]int }

// LoadBalance reads a balance.
func (s *Store) LoadBalance(id string) int { return s.balances[id] }

// SaveBalance writes a balance.
func (s *Store) SaveBalance(id string, v int) { s.balances[id] = v }
