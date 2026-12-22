package main

import (
	"github.com/pascalandy/nicely/providers/gzip"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(gzip.Provider) }
