package main

import (
	"github.com/pascalandy/nicely/providers/qrencode"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(qrencode.Provider) }
