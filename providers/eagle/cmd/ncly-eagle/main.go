// Command ncly-eagle runs the Eagle provider as an external provider.
package main

import (
	"github.com/pascalandy/nicely/providers/eagle"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(eagle.Provider) }
