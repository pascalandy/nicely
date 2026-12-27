package boundary

import (
	"go/types"
	"io/fs"
	"maps"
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
	want := maps.Clone(childEnvironments)
	// These slices carry other data or enter the filter itself.
	maps.Copy(want, map[string]environmentInput{
		sdk + "analysis.Check":                        {index: 0}, // package patterns
		sdk + "command.Scan":                          {index: 1}, // arguments
		"(" + sdk + "contract.Manifest).Owns":         {index: 0}, // command path
		sdk + "providerrepo.Test":                     {index: 0}, // go test arguments
		sdk + "providertest.Refuses":                  {index: 4}, // paths
		"(*" + sdk + "providertest.Coverage).Observe": {index: 0}, // command words
		sdk + "runner.Environ":                        {index: 0}, // filtered before use
	})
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
				name := fn.FullName()
				if expected, ok := want[name]; ok && in == expected {
					delete(want, name)
					continue
				}
				t.Errorf("classify %s parameter %d (%s) in childEnvironments", name, i, param)
			}
		}
	}
	for name := range want {
		t.Errorf("stale string slice classification for %s", name)
	}
}

func stringSlice(typ types.Type) bool {
	return types.Identical(typ.Underlying(), types.NewSlice(types.Typ[types.String]))
}
