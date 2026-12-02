package workflows

import fs "os"

// Exporter is how a workflow would write: it is never called here, only referred to.
func Exporter() func(string, []byte, fs.FileMode) error { return fs.WriteFile }
