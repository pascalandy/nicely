package main

import (
	"github.com/pascalandy/nicely/providers/sox"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(sox.Provider) }
