// Command test runs Go tests and prints their collected notices after the package results.
package main

import (
	"os"

	"github.com/pascalandy/nicely/sdk/providerrepo"
)

func main() {
	os.Exit(providerrepo.Test(os.Args[1:]))
}
