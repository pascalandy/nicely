package main

import (
	"github.com/pascalandy/nicely/providers/mise"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(mise.Provider) }
