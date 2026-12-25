package main

import (
	"github.com/pascalandy/nicely/providers/pdftk"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(pdftk.Provider) }
