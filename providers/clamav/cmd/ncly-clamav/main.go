package main

import (
	"github.com/pascalandy/nicely/providers/clamav"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(clamav.Provider) }
