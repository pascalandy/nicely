package main

import (
	"github.com/pascalandy/nicely/providers/darktablecli"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() {
	provider.Main(darktablecli.Provider)
}
