package main

import (
	"github.com/pascalandy/nicely/providers/dateutils"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(dateutils.Provider) }
