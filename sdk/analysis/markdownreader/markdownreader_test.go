package markdownreader

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestMarkdownReader(t *testing.T) {
	const base = "github.com/pascalandy/nicely/"
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{
		base + "tools/cmd/newcheck/read.go": `package newcheck
 import (s "strings"; "regexp")
 const marker="~~"+"~"
 const title="## "+"Setup"
 const page=title+"\n\nRun setup.\n"
 func current(saved []byte)bool{return string(saved)==page}
 func read(line string){
 _=s.HasPrefix(line,marker) // want "sdk/markdown"
 _,_=s.CutPrefix(line,"## ") // want "sdk/markdown"
 _=s.TrimLeft(line,"#") // want "sdk/markdown"
 _=regexp.MustCompile("^(#{1,6}) ") // want "sdk/markdown"
 _=line=="` + "```" + `" // want "sdk/markdown"
 _=s.HasPrefix(line,"#")
 _=s.HasPrefix(line,"# ")
 _=s.HasPrefix(line,"##") // want "sdk/markdown"
 _=s.HasPrefix(line,"~~~sh") // want "sdk/markdown"
 _=regexp.MustCompile("^## (.+)$") // want "sdk/markdown"
 _=regexp.MustCompile("(?m)^## (.+)$") // want "sdk/markdown"
 _=regexp.MustCompile("(?m)^## Install$") // want "sdk/markdown"
 _=regexp.MustCompile("(?m)^~~~(bash|go)$") // want "sdk/markdown"
 _=regexp.MustCompile("^[[:punct:]]")
 _=regexp.MustCompile("^[^a-zA-Z0-9]+$")
 _=regexp.MustCompile("^# ")
 _=regexp.MustCompile("^(word|### Heading)$") // want "sdk/markdown"
 _=regexp.MustCompile("^#+ +") // want "sdk/markdown"
 _=regexp.MustCompile("^~{3,}") // want "sdk/markdown"
 _=regexp.MustCompile("^~~~") // want "sdk/markdown"
 _=regexp.MustCompile("^ {0,3}(#{1,6}) +") // want "sdk/markdown"
 _=regexp.MustCompile("^\\S+$")
 _=regexp.MustCompile("^.+$")
 _=regexp.MustCompile("^##? (.+)$") // want "sdk/markdown"
 _=s.TrimPrefix(line,"### ") // want "sdk/markdown"
 _=line!="~~~" // want "sdk/markdown"
 _=line=="~~~" // markdownreader: a literal sentinel in a different format
 _=line=="~~~" // markdownreader: // want "sdk/markdown"
 _=s.HasPrefix(line,"## Title") // want "sdk/markdown"
 const install = "## " + "Install"
 _=line==install // want "sdk/markdown"
 _=line=="## Install\n" // want "sdk/markdown"
 _=s.HasPrefix(line,install+"\r\n") // want "sdk/markdown"
 _=s.HasPrefix(line,page)
 _=line!=title+"\n\n"
 _=s.TrimPrefix(line,title+"\r\nbody")
 _,_=s.CutPrefix(line,title+"\n\r\n")
 switch line {case page:}
 _="### Section"!=line // want "sdk/markdown"
 _=s.TrimPrefix(line,"#### Section") // want "sdk/markdown"
 _,_=s.CutPrefix(line,"##### Section") // want "sdk/markdown"
 switch line {
 case "######\tDetails": // want "sdk/markdown"
 case "# shell comment","####### Too deep","##word":
 }
 var b s.Builder
 b.WriteString(install)
 b.WriteString("## Title")
 _=s.Join([]string{"### Later", "content"},"\n")
 _=line=="# shell comment"
 _=s.HasPrefix(line,"# Install")
 _=s.TrimSuffix(line,"#")
 _=regexp.MustCompile("^#[0-9]+")
 }`,
		base + "tools/cmd/newcheck/read_test.go": `package newcheck
 import "strings"
 var _=strings.HasPrefix("text","## ")`,
		base + "providers/parser/read.go": `package parser
 import "strings"
 var _=strings.HasPrefix("text","## ")`,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	analysistest.Run(t, dir, Analyzer, base+"tools/cmd/newcheck", base+"providers/parser")
}
