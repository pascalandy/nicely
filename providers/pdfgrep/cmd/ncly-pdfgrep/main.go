package main

import (
	"github.com/pascalandy/nicely/providers/pdfgrep"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(pdfgrep.Provider) }
