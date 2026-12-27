package main

import (
	"github.com/pascalandy/nicely/providers/hledger"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(hledger.Provider) }
