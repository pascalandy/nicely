package main

import (
	"github.com/pascalandy/nicely/providers/imsg"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(imsg.Provider) }
