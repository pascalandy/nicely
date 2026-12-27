package main

import (
	"github.com/pascalandy/nicely/providers/pandoc"
	"github.com/pascalandy/nicely/providers/pandoc/client"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { client.PrivateOutputs(); provider.Main(pandoc.Provider) }
