package workflows

import "example.com/fx/internal/hrm/commands"

// Export asks the command.
func Export() error { return commands.WriteFile("export.txt") }

// Shadow calls a function of a variable named os.
func Shadow() {
	os := struct{ WriteFile func(string) }{WriteFile: func(string) {}}
	os.WriteFile("export.txt")
}
