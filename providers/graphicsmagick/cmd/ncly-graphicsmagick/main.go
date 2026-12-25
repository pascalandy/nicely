package main

import (
	"github.com/pascalandy/nicely/providers/graphicsmagick"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(graphicsmagick.Provider) }
