package calibre

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	providertest.CompetingWriter(t, Provider, "calibre feed-to-epub", "out.epub", feedCall)
	providertest.CompetingWriter(t, Provider, "calibre epub-to-pdf", "out.pdf", writerBook("epub", "pdf"))
	providertest.CompetingWriter(t, Provider, "calibre pdf-to-epub", "out.epub", writerBook("pdf", "epub"))
}

func writerBook(from, to string) func(*testing.T, string, string) provider.Call {
	return func(t *testing.T, output, action string) provider.Call {
		src := writeFile(t, t.TempDir()+"/book."+from, fixture(t, "book."+from))
		result := writeFile(t, t.TempDir()+"/book."+to, fixture(t, "book."+to))
		tool(t, action+"/bin/cp '"+result+"' \"$2\"")
		return newCall(t, from+"-to-"+to, nil, src, output)
	}
}
