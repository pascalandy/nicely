// Command ncly-video-convert runs the named conversion fixture.
package main

import (
	"github.com/pascalandy/nicely/sdk/provider"
	video "github.com/pascalandy/nicely/testdata/providers/video-convert"
)

func main() { provider.Main(video.Provider) }
