package main

import (
	"github.com/pascalandy/nicely/providers/tmsu"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(tmsu.Provider) }
