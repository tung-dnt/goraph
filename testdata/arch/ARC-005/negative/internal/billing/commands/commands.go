package commands

import "example.com/fx/internal/billing/store"

// Approve writes a balance.
func Approve(s *store.Store, id string) { s.SaveBalance(id, 1) }
