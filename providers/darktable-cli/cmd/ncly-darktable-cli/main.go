package main

import (
	"os"

	"github.com/pascalandy/nicely/providers/darktable-cli"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() {
	// Direct callers may include the second root word. Core already consumes both.
	if len(os.Args) > 2 && os.Args[1] == "cli" && os.Args[2] == "export" {
		os.Args = append(os.Args[:1], os.Args[2:]...)
	}
	provider.Main(darktable.Provider)
}
