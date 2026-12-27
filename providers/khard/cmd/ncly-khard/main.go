package main

import (
	"github.com/pascalandy/nicely/providers/khard"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(khard.Provider) }
