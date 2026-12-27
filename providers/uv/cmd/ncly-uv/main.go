package main

import (
	"github.com/pascalandy/nicely/providers/uv"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(uv.Provider) }
