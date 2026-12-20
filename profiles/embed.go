// Package profiledata embeds the built-in OS and device profiles.
package profiledata

import "embed"

//go:embed schema.json os/*.json device/*.json
var FS embed.FS
