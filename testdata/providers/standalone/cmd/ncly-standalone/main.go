// Command ncly-standalone runs the standalone provider.
package main

import (
	"example.com/standalone"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(standalone.Provider) }
