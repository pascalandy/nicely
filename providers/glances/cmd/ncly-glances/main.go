package main

import (
	"github.com/pascalandy/nicely/providers/glances"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(glances.Provider) }
