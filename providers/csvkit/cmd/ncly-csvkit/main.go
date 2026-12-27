package main

import (
	"github.com/pascalandy/nicely/providers/csvkit"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(csvkit.Provider) }
