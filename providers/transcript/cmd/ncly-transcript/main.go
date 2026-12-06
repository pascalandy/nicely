// Command ncly-transcript runs the transcript provider as an external
// provider.
package main

import (
	"github.com/pascalandy/nicely/providers/transcript"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(transcript.Provider) }
