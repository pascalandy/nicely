package main

import (
	"github.com/pascalandy/nicely/providers/zk"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(zk.Provider) }
