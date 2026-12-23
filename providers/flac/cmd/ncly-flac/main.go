// Command ncly-flac runs the official Nicely flac provider.
package main

import (
	"github.com/pascalandy/nicely/providers/flac"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(flac.Provider) }
