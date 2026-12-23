package main

import (
	"github.com/pascalandy/nicely/providers/lame"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(lame.Provider) }
