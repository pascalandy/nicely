package main

import (
	"github.com/pascalandy/nicely/providers/scanimage"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(scanimage.Provider) }
