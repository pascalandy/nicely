// Command ncly-video-subtitle runs the named completion provider fixture.
package main

import (
	"github.com/pascalandy/nicely/sdk/provider"
	video "github.com/pascalandy/nicely/testdata/providers/video-subtitle"
)

func main() { provider.Main(video.Provider) }
