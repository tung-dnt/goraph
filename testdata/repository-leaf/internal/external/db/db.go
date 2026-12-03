// Package db stands in for the queries sqlc generates.
package db

import "context"

// Queries runs the workspace's SQL.
type Queries struct{}

// LeaveTaken is a use-case query: only the column the leaf needs.
func (q *Queries) LeaveTaken(_ context.Context, _ string) (int, error) { return 0, nil }
