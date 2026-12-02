package workflows

import "os"

// Export writes a file, which a workflow has no capability for.
func Export(b []byte) error { return os.WriteFile("export.txt", b, 0o600) }
