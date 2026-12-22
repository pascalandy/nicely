package main

import (
	"github.com/pascalandy/nicely/providers/zstd"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(zstd.Provider) }
