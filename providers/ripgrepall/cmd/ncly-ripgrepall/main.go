package main

import (
	"github.com/pascalandy/nicely/providers/ripgrepall"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(ripgrepall.Provider) }
