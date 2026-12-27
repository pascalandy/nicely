package main

import (
	"github.com/pascalandy/nicely/providers/whispercpp"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(whispercpp.Provider) }
