// Package assets holds files embedded into the tickr binary.
package assets

import _ "embed"

// Chime is a short two-note bell (synthesised for Tickr, free to use).
//
//go:embed chime.wav
var Chime []byte
