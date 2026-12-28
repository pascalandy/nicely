package boundary

import (
	"go/types"
	"io/fs"
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
	"golang.org/x/tools/go/packages"
)

func TestBoundary(t *testing.T) {
	analysistest.Run(t, filepath.Join("..", "..", ".."), Analyzer, "./sdk/analysis/boundary/testdata/cases")
}

// A string slice can carry a whole environment, regardless of the parameter name.
func TestSDKEnvironmentInputs(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	// packages.Load reads the SDK in another process, which the Go test cache cannot see.
	// Reading each folder here makes a new or changed file run this test again.
	if err := filepath.WalkDir(filepath.Join(root, "sdk"), func(_ string, _ fs.DirEntry, err error) error { return err }); err != nil {
		t.Fatal(err)
	}
	pkgs, err := packages.Load(&packages.Config{Mode: packages.LoadAllSyntax, Dir: root}, "./sdk/...")
	if err != nil {
		t.Fatal(err)
	}
	if packages.PrintErrors(pkgs) > 0 || len(pkgs) == 0 {
		t.Fatal("could not inspect SDK signatures")
	}
	type input struct {
		name string
		environmentInput
	}
	want := map[input]bool{}
	for name, in := range childEnvironments {
		want[input{name, in}] = true
	}
	// These slices carry other data or enter the filter itself.
	for _, other := range []struct {
		name  string
		index int
	}{
		{sdk + "analysis.Check", 0},                        // package patterns
		{sdk + "command.Scan", 1},                          // arguments
		{"(" + sdk + "contract.Manifest).Owns", 0},         // command path
		{sdk + "platform.PrepareOutputs", 1},               // files
		{sdk + "platform.PrepareOutputs", 2},               // folders
		{sdk + "providerrepo.Test", 0},                     // go test arguments
		{sdk + "providertest.RequiresAll", 3},              // required result items
		{sdk + "providertest.Refuses", 4},                  // paths
		{"(*" + sdk + "providertest.Coverage).Observe", 0}, // command words
		{sdk + "runner.Environ", 0},                        // filtered before use
	} {
		want[input{other.name, environmentInput{index: other.index}}] = true
	}
	for _, pkg := range pkgs {
		for _, obj := range pkg.TypesInfo.Defs {
			fn, ok := obj.(*types.Func)
			if !ok || !fn.Exported() {
				continue
			}
			params := fn.Signature().Params()
			for i := range params.Len() {
				param := params.At(i)
				in := environmentInput{index: i}
				if field, _, _ := types.LookupFieldOrMethod(param.Type(), false, pkg.Types, "Env"); field != nil && stringSlice(field.Type()) {
					in.options = param.Type().String()
				} else if !stringSlice(param.Type()) {
					continue
				}
				key := input{fn.FullName(), in}
				if want[key] {
					delete(want, key)
					continue
				}
				t.Errorf("classify %s parameter %d (%s): add it to childEnvironments when it reaches a child, or to the other slices of this test", key.name, i, param)
			}
		}
	}
	for in := range want {
		t.Errorf("stale string slice classification for %s parameter %d", in.name, in.index)
	}
}

func stringSlice(typ types.Type) bool {
	return types.Identical(typ.Underlying(), types.NewSlice(types.Typ[types.String]))
}
