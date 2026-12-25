package main

import (
	"github.com/pascalandy/nicely/providers/testdisk"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(testdisk.Provider) }
