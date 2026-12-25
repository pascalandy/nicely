package main

import (
	"github.com/pascalandy/nicely/providers/sqlite"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(sqlite.Provider) }
