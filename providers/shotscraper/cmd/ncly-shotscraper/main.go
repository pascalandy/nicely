package main

import (
	"github.com/pascalandy/nicely/providers/shotscraper"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(shotscraper.Provider) }
