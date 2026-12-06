// Command providerrepo runs repository tasks through the shared SDK, including from a downloaded Nicely module.
package main

import (
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providerrepo"
)

func main() {
	providerrepo.Main(provider.Provider{})
}
