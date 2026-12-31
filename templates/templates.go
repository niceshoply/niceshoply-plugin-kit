// Package templates embeds the five official extension scaffolds.
package templates

import "embed"

// Files contains the official v0.1 templates.
//
//go:embed all:remote-notify all:remote-payment all:sidecar-payment all:admin-slot all:wasm-fee
var Files embed.FS
