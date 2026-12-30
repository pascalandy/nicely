package main

import (
	"github.com/pascalandy/nicely/providers/calibre"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(calibre.Provider) }
