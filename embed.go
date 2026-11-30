// Package taco is the harness product the taco binary installs: payload/
// and modules/, embedded, so `taco init` needs no harness checkout.
package taco

import "embed"

// Payload holds payload/ and modules/ as this tree has them, dotfiles
// included (all:); embed_test.go holds it to the tracked files.
//
//go:embed all:payload all:modules
var Payload embed.FS
