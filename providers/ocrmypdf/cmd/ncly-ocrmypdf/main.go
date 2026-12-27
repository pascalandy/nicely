package main

import (
	"github.com/pascalandy/nicely/providers/ocrmypdf"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(ocrmypdf.Provider) }
