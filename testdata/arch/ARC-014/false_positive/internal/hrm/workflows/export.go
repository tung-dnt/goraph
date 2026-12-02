package workflows

import "example.com/fx/internal/hrm/operations"

// Export asks the operation.
func Export() error { return operations.WriteFile("export.txt") }

// Shadow calls a function of a variable named os.
func Shadow() {
	os := struct{ WriteFile func(string) }{WriteFile: func(string) {}}
	os.WriteFile("export.txt")
}
