package main

import (
	"github.com/pascalandy/nicely/providers/jrnl"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(jrnl.Provider) }
