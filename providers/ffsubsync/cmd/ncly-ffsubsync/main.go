package main

import (
	"github.com/pascalandy/nicely/providers/ffsubsync"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(ffsubsync.Provider) }
