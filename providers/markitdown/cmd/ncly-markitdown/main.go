package main

import (
	"github.com/pascalandy/nicely/providers/markitdown"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(markitdown.Provider) }
