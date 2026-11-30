// Package l3dp embeds the plugin manifest, migrations, configuration and management pages.
package l3dp

import "embed"

// EmbeddedFiles is consumed by the official source-plugin asset registrar.
//
//go:embed plugin.yaml frontend manifest
var EmbeddedFiles embed.FS
