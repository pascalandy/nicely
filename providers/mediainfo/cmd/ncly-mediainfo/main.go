package main

import (
	"github.com/pascalandy/nicely/providers/mediainfo"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(mediainfo.Provider) }
