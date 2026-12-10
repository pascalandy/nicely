package main

import (
	"github.com/pascalandy/nicely/providers/handbrake"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(handbrake.Provider) }
