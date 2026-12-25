package main

import (
	"runtime/debug"

	"github.com/pascalandy/nicely/providers/miller"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() {
	// A call lives for a fraction of a second, and most of its garbage comes from reading the large manifest.
	// Fewer collections save about a third of its processor time.
	debug.SetGCPercent(800)
	provider.Main(miller.Provider)
}
