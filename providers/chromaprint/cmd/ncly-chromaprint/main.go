package main

import (
	"github.com/pascalandy/nicely/providers/chromaprint"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(chromaprint.Provider) }
