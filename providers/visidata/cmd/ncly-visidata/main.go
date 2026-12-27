package main

import (
	"github.com/pascalandy/nicely/providers/visidata"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(visidata.Provider) }
