package main

import (
	"github.com/pascalandy/nicely/providers/himalaya"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(himalaya.Provider) }
