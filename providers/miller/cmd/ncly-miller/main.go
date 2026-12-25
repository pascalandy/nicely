package main

import (
	"github.com/pascalandy/nicely/providers/miller"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(miller.Provider) }
