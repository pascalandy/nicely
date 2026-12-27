package main

import (
	"github.com/pascalandy/nicely/providers/chromium"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(chromium.Provider) }
