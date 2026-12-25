package main

import (
	"github.com/pascalandy/nicely/providers/ouch"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(ouch.Provider) }
