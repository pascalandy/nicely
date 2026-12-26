package main

import (
	"runtime/debug"

	"github.com/pascalandy/nicely/providers/qsv"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() {
	// A call reads a large manifest once and ends soon after, so a collection during the start only costs time.
	// The client restores the default before it reads data.
	debug.SetGCPercent(1000)
	provider.Main(qsv.Provider)
}
