package files

import "os"

// Write writes a file.
func Write(b []byte) error { return os.WriteFile("export.txt", b, 0o600) }
