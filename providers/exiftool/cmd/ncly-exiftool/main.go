package main

import (
	"github.com/pascalandy/nicely/providers/exiftool"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(exiftool.Provider) }
