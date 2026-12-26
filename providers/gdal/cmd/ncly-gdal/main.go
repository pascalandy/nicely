package main

import (
	"github.com/pascalandy/nicely/providers/gdal"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(gdal.Provider) }
