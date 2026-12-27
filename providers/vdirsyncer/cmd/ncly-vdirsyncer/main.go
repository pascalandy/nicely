package main

import (
	"github.com/pascalandy/nicely/providers/vdirsyncer"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(vdirsyncer.Provider) }
