package main

import (
	"github.com/pascalandy/nicely/providers/sdcv"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(sdcv.Provider) }
