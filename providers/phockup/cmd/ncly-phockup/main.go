package main

import (
	"github.com/pascalandy/nicely/providers/phockup"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(phockup.Provider) }
