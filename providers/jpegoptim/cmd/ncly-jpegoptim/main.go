package main

import (
	"github.com/pascalandy/nicely/providers/jpegoptim"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(jpegoptim.Provider) }
