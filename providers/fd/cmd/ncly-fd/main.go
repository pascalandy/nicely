package main

import (
	"github.com/pascalandy/nicely/providers/fd"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(fd.Provider) }
