package stagedreplace_test

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/analysis/stagedreplace"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestStagedReplace(t *testing.T) {
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{"cases/output.go": cases, "golang.org/x/sys/unix/rename.go": unixFixture})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	analysistest.Run(t, dir, stagedreplace.Analyzer, "cases")
}

const cases = `package cases
import disk "os"
import "golang.org/x/sys/unix"

func move(root *disk.Root,stage,dest string){
 disk.Rename(stage,dest) // want "platform.PublishStaged"
 root.Rename(stage,dest) // want "platform.PublishStaged"
 alias:=disk.Rename // want "platform.PublishStaged"
 alias(stage,dest)
 disk.Link(stage,dest)
 unix.Renameat2(0,stage,0,dest,unix.RENAME_NOREPLACE)
 const local=unix.RENAME_NOREPLACE
 unix.Renameat2(0,stage,0,dest,local)
 unix.Renameat2(0,stage,0,dest,0) // want "platform.PublishStaged"
 // stagedreplace:
 disk.Rename(stage,dest) // want "platform.PublishStaged"
 // stagedreplace: Both paths are private names in the stage.
 disk.Rename(stage,stage+".old")
}

type other struct{}
func(other)Rename(string,string){}
func independent(o other){o.Rename("a","b")}
`

const unixFixture = `package unix
const RENAME_NOREPLACE=1
func Renameat2(int,string,int,string,int){}
`
