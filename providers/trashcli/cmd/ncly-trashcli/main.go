package main

import (
	"github.com/pascalandy/nicely/providers/trashcli"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(trashcli.Provider) }
