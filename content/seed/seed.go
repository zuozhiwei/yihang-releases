package seed

import _ "embed"

// Data contains the same baseline for the server and the offline desktop preview.
//
//go:embed courses.json
var Data string
