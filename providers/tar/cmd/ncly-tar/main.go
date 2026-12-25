package main

import (
	"github.com/pascalandy/nicely/providers/tar"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(tar.Provider) }
