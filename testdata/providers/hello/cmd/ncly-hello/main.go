// Command ncly-hello runs the hello fixture as an external provider.
package main

import (
	"github.com/pascalandy/nicely/sdk/provider"
	hello "github.com/pascalandy/nicely/testdata/providers/hello"
)

func main() { provider.Main(hello.Provider) }
