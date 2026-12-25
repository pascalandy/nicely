package main

import (
	"github.com/pascalandy/nicely/providers/dust"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(dust.Provider) }
