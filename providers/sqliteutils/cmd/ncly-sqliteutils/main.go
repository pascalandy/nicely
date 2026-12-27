package main

import (
	"github.com/pascalandy/nicely/providers/sqliteutils"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(sqliteutils.Provider) }
