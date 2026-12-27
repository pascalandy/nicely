package mkvtoolnix

import (
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestResultsGuard(t *testing.T) {
	items := []string{`/bin/cp "$COPY" "${3%.mkv}-001.mkv"`, `/bin/cp "$COPY" "${3%.mkv}-002.mkv"`}
	providertest.RequiresAll(t, Provider, "mkvtoolnix split", items, func(t *testing.T, results []string) providertest.FileCase {
		s := tool(t, `case "$all" in *" --split "*) `+strings.Join(results, "; ")+"\nexit 0;; esac")
		c := newCall(t, "split", flags{"at": "1s"}, s.dir+"/a.mkv", s.dir+"/x.mkv")
		return providertest.FileCase{Call: c, Protected: []string{s.dir}}
	})
}
