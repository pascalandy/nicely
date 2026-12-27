package main

import (
	"github.com/pascalandy/nicely/providers/libreoffice"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(libreoffice.Provider) }
