package main

import (
	"github.com/pascalandy/nicely/providers/pdfcpu"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(pdfcpu.Provider) }
