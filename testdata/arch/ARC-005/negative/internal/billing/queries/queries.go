package queries

import "example.com/fx/internal/billing/store"

// Balance reads a balance.
func Balance(s *store.Store, id string) int { return s.LoadBalance(id) }
