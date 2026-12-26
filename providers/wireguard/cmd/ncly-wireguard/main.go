package main

import (
	"github.com/pascalandy/nicely/providers/wireguard"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(wireguard.Provider) }
