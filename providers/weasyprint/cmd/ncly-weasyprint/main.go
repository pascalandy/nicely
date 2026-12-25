package main

import (
	"github.com/pascalandy/nicely/providers/weasyprint"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(weasyprint.Provider) }
