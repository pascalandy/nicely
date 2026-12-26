package main

import (
	"github.com/pascalandy/nicely/providers/rsync"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(rsync.Provider) }
