package main

import (
	"github.com/pascalandy/nicely/providers/poppler"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(poppler.Provider) }
