package main

import (
	"github.com/pascalandy/nicely/providers/age"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(age.Provider) }
