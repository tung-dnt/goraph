package queries

import "example.com/fx/internal/billing/store"

// Balance reads a balance, and writes it back.
func Balance(s *store.Store, id string) int {
	v := s.LoadBalance(id)
	s.SaveBalance(id, v)
	return v
}
