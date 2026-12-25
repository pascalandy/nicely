package main

import (
	"github.com/pascalandy/nicely/providers/imagemagick"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(imagemagick.Provider) }
