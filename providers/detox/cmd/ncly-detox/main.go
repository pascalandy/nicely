package main

import (
	"github.com/pascalandy/nicely/providers/detox"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(detox.Provider) }
