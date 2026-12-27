package main

import (
	"github.com/pascalandy/nicely/providers/atomicparsley"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(atomicparsley.Provider) }
