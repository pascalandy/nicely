// Command export writes the named fixtures' embedded sidecars for verification.
package main

import (
	"log"
	"os"

	"github.com/pascalandy/nicely/sdk/provider"
	convert "github.com/pascalandy/nicely/testdata/providers/video-convert"
	subtitle "github.com/pascalandy/nicely/testdata/providers/video-subtitle"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: export DIRECTORY")
	}
	for _, e := range []provider.Provider{convert.Provider, subtitle.Provider} {
		if err := provider.Check(e); err != nil {
			log.Fatal(err)
		}
		if err := provider.Export(e, os.Args[1]); err != nil {
			log.Fatal(err)
		}
	}
}
