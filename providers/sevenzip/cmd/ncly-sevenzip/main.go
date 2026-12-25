package main

import (
	"github.com/pascalandy/nicely/providers/sevenzip"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(sevenzip.Provider) }
