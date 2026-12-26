package main

import (
	"github.com/pascalandy/nicely/providers/gifski"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(gifski.Provider) }
