package main

import (
	"github.com/pascalandy/nicely/providers/kepubify"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(kepubify.Provider) }
