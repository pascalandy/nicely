package main

import (
	"github.com/pascalandy/nicely/providers/docling"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(docling.Provider) }
