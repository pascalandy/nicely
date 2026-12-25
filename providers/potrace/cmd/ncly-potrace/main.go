package main

import (
	"github.com/pascalandy/nicely/providers/potrace"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(potrace.Provider) }
