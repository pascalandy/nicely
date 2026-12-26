package main

import (
	"github.com/pascalandy/nicely/providers/openvpn"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(openvpn.Provider) }
