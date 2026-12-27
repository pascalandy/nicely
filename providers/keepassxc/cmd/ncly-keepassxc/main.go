package main

import (
	"github.com/pascalandy/nicely/providers/keepassxc"
	"github.com/pascalandy/nicely/providers/keepassxc/client"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() {
	client.PrivateOutputs()
	provider.Main(keepassxc.Provider)
}
