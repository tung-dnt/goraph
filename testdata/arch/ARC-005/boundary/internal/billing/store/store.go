package store

// Store is what an SDK would be: the ledger of balances.
type Store struct{ balances map[string]int }

// LoadBalance reads a balance.
func (s *Store) LoadBalance(id string) int { return s.balances[id] }

// SaveBalance writes a balance.
func (s *Store) SaveBalance(id string, v int) { s.balances[id] = v }

// Ledger is what a caller that does not know the Store posts to.
type Ledger interface{ Post(id string) }

// Post is the Ledger's, and writes.
func (s *Store) Post(id string) { s.SaveBalance(id, 1) }
