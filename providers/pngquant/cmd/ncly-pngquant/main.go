package main

import (
	"github.com/pascalandy/nicely/providers/pngquant"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(pngquant.Provider) }
