package main

import (
	"github.com/pascalandy/nicely/providers/duf"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(duf.Provider) }
