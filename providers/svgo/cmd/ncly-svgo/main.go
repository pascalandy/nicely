package main

import (
	"github.com/pascalandy/nicely/providers/svgo"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(svgo.Provider) }
