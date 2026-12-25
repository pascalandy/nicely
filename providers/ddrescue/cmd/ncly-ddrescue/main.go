package main

import (
	"github.com/pascalandy/nicely/providers/ddrescue"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(ddrescue.Provider) }
