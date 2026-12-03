// Package env reads the environment, which a shared helper may not do.
package env

import (
	"os"

	"example.com/hrm/internal/hrm/domain"
)

// Get reads a variable.
func Get(k string) string { return os.Getenv(k) }

// Zero names a domain type, which a shared helper may not import.
func Zero() domain.LeaveBalance { return domain.LeaveBalance{} }
