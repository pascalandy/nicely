package main

import (
	"github.com/pascalandy/nicely/providers/khal"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(khal.Provider) }
