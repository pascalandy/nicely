package main

import (
	"github.com/pascalandy/nicely/providers/rmlint"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(rmlint.Provider) }
