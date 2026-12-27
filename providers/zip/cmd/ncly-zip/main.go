package main

import (
	"github.com/pascalandy/nicely/providers/zip"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(zip.Provider) }
