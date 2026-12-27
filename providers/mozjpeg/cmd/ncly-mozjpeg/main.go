package main

import (
	"github.com/pascalandy/nicely/providers/mozjpeg"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(mozjpeg.Provider) }
