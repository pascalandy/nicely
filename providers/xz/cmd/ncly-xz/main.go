package main

import (
	"github.com/pascalandy/nicely/providers/xz"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(xz.Provider) }
