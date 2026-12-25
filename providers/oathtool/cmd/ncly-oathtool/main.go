package main

import (
	"github.com/pascalandy/nicely/providers/oathtool"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(oathtool.Provider) }
