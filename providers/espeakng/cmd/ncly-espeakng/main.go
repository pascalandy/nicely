package main

import (
	"github.com/pascalandy/nicely/providers/espeakng"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(espeakng.Provider) }
