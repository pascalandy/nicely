package main

import (
	"github.com/pascalandy/nicely/providers/beancount"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(beancount.Provider) }
