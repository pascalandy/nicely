package main

import (
	"github.com/pascalandy/nicely/providers/rename"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(rename.Provider) }
