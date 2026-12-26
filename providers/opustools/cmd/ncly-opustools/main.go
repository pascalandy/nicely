package main

import (
	"github.com/pascalandy/nicely/providers/opustools"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(opustools.Provider) }
