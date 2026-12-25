package main

import (
	"github.com/pascalandy/nicely/providers/yq"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(yq.Provider) }
