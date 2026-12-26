package main

import (
	"github.com/pascalandy/nicely/providers/jdupes"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(jdupes.Provider) }
