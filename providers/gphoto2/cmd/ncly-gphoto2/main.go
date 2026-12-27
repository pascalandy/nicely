package main

import (
	"github.com/pascalandy/nicely/providers/gphoto2"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(gphoto2.Provider) }
