package main

import (
	"github.com/pascalandy/nicely/providers/atool"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(atool.Provider) }
