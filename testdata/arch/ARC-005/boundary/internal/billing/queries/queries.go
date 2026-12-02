package queries

import "example.com/fx/internal/billing/store"

// Balance posts through the ledger it is given.
func Balance(l store.Ledger, id string) { l.Post(id) }
