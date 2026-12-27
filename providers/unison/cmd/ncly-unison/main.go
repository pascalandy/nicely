package main

import (
	"github.com/pascalandy/nicely/providers/unison"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(unison.Provider) }
