package main

import (
	"github.com/pascalandy/nicely/providers/numbat"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(numbat.Provider) }
