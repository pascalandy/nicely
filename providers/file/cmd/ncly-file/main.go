package main

import (
	"github.com/pascalandy/nicely/providers/file"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(file.Provider) }
