package main

import (
	"github.com/pascalandy/nicely/providers/jq"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(jq.Provider) }
