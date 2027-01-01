package notices

import _ "embed"

//go:embed dev-status.md
var embeddedDevStatus string

func EmbeddedDevStatus() string {
	return embeddedDevStatus
}
