package main

import (
	"github.com/pascalandy/nicely/providers/mpv"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(mpv.Provider) }
