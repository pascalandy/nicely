package main

import (
	"github.com/pascalandy/nicely/providers/autoeditor"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(autoeditor.Provider) }
