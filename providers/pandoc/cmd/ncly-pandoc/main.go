package main

import (
	"syscall"

	"github.com/pascalandy/nicely/providers/pandoc"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { syscall.Umask(0o077); provider.Main(pandoc.Provider) }
