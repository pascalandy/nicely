package main

import (
	"github.com/pascalandy/nicely/providers/timewarrior"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(timewarrior.Provider) }
