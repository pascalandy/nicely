package main

import (
	"github.com/pascalandy/nicely/providers/taskwarrior"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(taskwarrior.Provider) }
