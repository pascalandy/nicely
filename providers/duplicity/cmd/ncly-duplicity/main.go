package main

import (
	"github.com/pascalandy/nicely/providers/duplicity"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(duplicity.Provider) }
