package main

import (
	"github.com/pascalandy/nicely/providers/duckdb"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(duckdb.Provider) }
