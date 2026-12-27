package main

import (
	"github.com/pascalandy/nicely/providers/buku"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(buku.Provider) }
