package main

import (
	"github.com/pascalandy/nicely/providers/singlefile"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(singlefile.Provider) }
