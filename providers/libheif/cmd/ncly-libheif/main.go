package main

import (
	"github.com/pascalandy/nicely/providers/libheif"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(libheif.Provider) }
