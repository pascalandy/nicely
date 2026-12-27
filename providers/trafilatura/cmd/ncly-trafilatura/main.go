package main

import (
	"github.com/pascalandy/nicely/providers/trafilatura"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(trafilatura.Provider) }
