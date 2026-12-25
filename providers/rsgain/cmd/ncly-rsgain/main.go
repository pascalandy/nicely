package main

import (
	"github.com/pascalandy/nicely/providers/rsgain"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(rsgain.Provider) }
