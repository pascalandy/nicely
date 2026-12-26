package main

import (
	"github.com/pascalandy/nicely/providers/veracrypt"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(veracrypt.Provider) }
