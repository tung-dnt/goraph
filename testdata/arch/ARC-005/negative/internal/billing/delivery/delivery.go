package delivery

import (
	"example.com/fx/internal/billing/commands"
	"example.com/fx/internal/billing/queries"
	"example.com/fx/internal/billing/store"
)

// Handle approves, then answers with the balance: the write is the command's.
func Handle(s *store.Store, id string) int {
	commands.Approve(s, id)
	return queries.Balance(s, id)
}
