package fileidentity_test

import (
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/analysis/fileidentity"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestFileIdentity(t *testing.T) {
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{"cases/files.go": cases})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	analysistest.Run(t, dir, fileidentity.Analyzer, "cases")
	root := filepath.Join("..", "..", "..")
	analysistest.Run(t, root, fileidentity.Analyzer, "./sdk/platform")
}

const cases = `package cases

import (
	"io/fs"
	disk "os"
	"time"
)

type file = fs.FileInfo

func savedSize(info,b,c file)bool{
 size:=info.Size()
 old:=info
 info=c
 return disk.SameFile(old,b)&&size==b.Size() // want "platform.Unchanged"
}
func distinctSize(a,b,c file)bool{
 size:=a.Size()
 a=c
 return disk.SameFile(a,b)&&size==b.Size()
}
func reassign(path string)bool{
 info,_:=disk.Lstat(path)
 old:=info
 info,_=disk.Lstat(path)
 return disk.SameFile(old,info)&&old.Size()==info.Size() // want "platform.Unchanged"
}
func unchangedAlias(info file)bool{
 old:=info
 return disk.SameFile(old,info)&&old.Size()==info.Size()
}
func changed(a, b disk.FileInfo) bool {
	return !disk.SameFile(a, b) || a.ModTime() != b.ModTime() // want "platform.Unchanged"
}

func equal(a, b file) bool {
	first, second := a, b
	same := disk.SameFile
	return same(first, second) && b.Mode() == a.Mode() // want "platform.Unchanged"
}

func times(a, b file) bool {
	return a.ModTime().Equal(b.ModTime()) && a.Size() == b.Size() // want "platform.Unchanged"
}

func separate(a, b file) bool {
	if !disk.SameFile(a, b) { // want "platform.Unchanged"
		return false
	}
	return a.Size() == b.Size()
}

type entry struct{ info file }

func nested(a, b entry) bool {
	return disk.SameFile(a.info, b.info) && !b.info.ModTime().Equal(a.info.ModTime()) // want "platform.Unchanged"
}

func identity(a, b, c file) bool {
	return disk.SameFile(a, b) && a.Size() == c.Size() && b.ModTime().Equal(c.ModTime())
}

func linked(a, b file) bool {
	// fileidentity: A hard link changes the source's change time.
	return disk.SameFile(a, b) && a.Size() == b.Size()
}

func empty(a, b file) bool {
	// fileidentity:
	return disk.SameFile(a, b) && a.Mode() == b.Mode() // want "platform.Unchanged"
}

type record interface {
	Size() int64
	ModTime() time.Time
}

func unrelated(a, b record) bool { return a.Size() == b.Size() && a.ModTime() == b.ModTime() }

func fromCall(a file, read func() file) bool {
	b := read()
	return disk.SameFile(a, b) && a.Mode() == b.Mode() // want "platform.Unchanged"
}

func nano(a,b file)bool{
 return disk.SameFile(a,b)&&a.ModTime().UnixNano()==b.ModTime().UnixNano() // want "platform.Unchanged"
}
func permissions(a,b file)bool{
 return !disk.SameFile(a,b)||a.Mode().Perm()!=b.Mode().Perm() // want "platform.Unchanged"
}
func assigned(a,b file)bool{
 var original file
 original=a
 return disk.SameFile(original,b)&&a.Size()==b.Size() // want "platform.Unchanged"
}
func functionValue(a,b file)bool{
 var same func(file,file)bool
 same=disk.SameFile
 return same(a,b)&&a.Size()==b.Size() // want "platform.Unchanged"
}
func reassigned(a,b,c file)bool{
 original:=a
 original=c
 return disk.SameFile(original,b)&&a.Size()==b.Size()
}
func circular(a,b file)bool{
 saved:=a
 a=saved
 return disk.SameFile(a,b)
}
`
