// Package builderapp embeds the YAML of the APX Builder app (app 999999),
// which `apx dev` imports into the reserved workspace "builder".
package builderapp

import "embed"

// FS holds app.yaml and pages/*.yaml at its root.
//
//go:embed app.yaml pages/*.yaml
var FS embed.FS
