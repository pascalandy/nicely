package main

import (
	"github.com/pascalandy/nicely/providers/editly"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(editly.Provider) }
