package queries

// Refresh would go func() {}() in the background, but does not.
func Refresh() string {
	goroutine := "go func() {}()"
	return goroutine
}
