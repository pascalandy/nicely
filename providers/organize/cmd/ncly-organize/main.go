package main

import (
	"github.com/pascalandy/nicely/providers/organize"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(organize.Provider) }
