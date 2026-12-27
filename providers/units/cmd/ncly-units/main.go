package main

import (
	"github.com/pascalandy/nicely/providers/units"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(units.Provider) }
