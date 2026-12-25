package main

import (
	"github.com/pascalandy/nicely/providers/qsv"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(qsv.Provider) }
