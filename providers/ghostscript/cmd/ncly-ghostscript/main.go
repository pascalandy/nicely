package main

import (
	"github.com/pascalandy/nicely/providers/ghostscript"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(ghostscript.Provider) }
