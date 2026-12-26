package main

import (
	"github.com/pascalandy/nicely/providers/watson"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(watson.Provider) }
