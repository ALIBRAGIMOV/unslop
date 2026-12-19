// Package skills embeds the canonical unslop skill, so setup installs
// exactly the instructions this binary was built and tested with.
package skills

import _ "embed"

// Unslop is the text of skills/unslop/SKILL.md.
//
//go:embed unslop/SKILL.md
var Unslop string
