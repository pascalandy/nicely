package main

import (
	"github.com/pascalandy/nicely/providers/fastfetch"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(fastfetch.Provider) }
