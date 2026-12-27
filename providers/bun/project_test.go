package bun

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func rejectLocal(t *testing.T, c provider.Call) {
	t.Helper()
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, filepath.Dir(c.Args[len(c.Args)-1]))
}

func TestProjectManifest(t *testing.T) {
	for _, doc := range []string{`{}`, `{"name":""}`, `{"name":42}`, `{"name":"a\"b"}`, `{"name":"a\\b"}`, `{"name":"@scope/app"}`, `{"name":"App"}`, `{"name":"app","name":"other"}`, `{"name":"app",}`, `{"name":"app","version":"latest"}`} {
		t.Run(doc, func(t *testing.T) { rejectLocal(t, guard("install")(t, []byte(doc)).Call) })
	}
	for _, key := range strings.Fields("workspaces devDependencies peerDependencies optionalDependencies bundledDependencies bundleDependencies overrides resolutions patchedDependencies catalog catalogs trustedDependencies") {
		t.Run(key, func(t *testing.T) {
			doc := fmt.Sprintf(`{"name":"app","%s":["dep"]}`, key)
			rejectLocal(t, guard("install")(t, []byte(doc)).Call)
		})
	}
}

func TestProjectInputs(t *testing.T) {
	for _, name := range strings.Fields("node_modules bun.lockb package-lock.json yarn.lock pnpm-lock.yaml .npmrc bunfig.toml") {
		t.Run(name, func(t *testing.T) {
			c := guard("install")(t, []byte(original)).Call
			path := filepath.Join(c.Args[0], name)
			if name == "node_modules" {
				if err := os.Mkdir(path, 0o700); err != nil {
					t.Fatal(err)
				}
			} else {
				put(t, path, "other")
			}
			rejectLocal(t, c)
		})
	}
	for _, doc := range []string{`{"name":"Dep","version":"1.0.0"}`, `{"name":"@scope/dep","version":"1.0.0"}`, `{"name":"dep","version":"latest"}`, `{"name":"dep","version":"1.0.0","bin":"cli.js"}`} {
		t.Run(doc, func(t *testing.T) {
			c := guard("add")(t, []byte(emptyProject)).Call
			writeArchive(t, c.Args[0]+"/new.tgz", "package/package.json", doc)
			rejectLocal(t, c)
		})
	}
	rejectLocal(t, guard("add")(t, []byte(original)).Call)
	rejectLocal(t, guard("remove")(t, []byte(emptyProject)).Call)
	for _, doc := range []string{`{"name":"dep","version":"1.0.0"}`, `{"name":"other","version":"2.0.0"}`} {
		c := guard("update")(t, []byte(original)).Call
		writeArchive(t, c.Args[0]+"/new.tgz", "package/package.json", doc)
		rejectLocal(t, c)
	}
}

func TestProjectPaths(t *testing.T) {
	for _, i := range []int{0, 1} {
		c := guard("install")(t, []byte(original)).Call
		path := c.Args[i]
		c.Args[i] = filepath.Dir(path) + "/../" + filepath.Base(filepath.Dir(path)) + "/" + filepath.Base(path)
		rejectLocal(t, c)
		link := filepath.Join(t.TempDir(), "link")
		target := path
		if i == 1 {
			target = filepath.Dir(path)
		}
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		c.Args[i] = link
		if i == 1 {
			c.Args[i] += "/" + filepath.Base(path)
		}
		rejectLocal(t, c)
	}
	c := guard("install")(t, []byte(original)).Call
	c.Args[1] = filepath.Dir(c.Args[1]) + "/" + strings.Repeat("x", 300)
	rejectLocal(t, c)
}

func TestProjectLock(t *testing.T) {
	c := guard("install")(t, []byte(original)).Call
	if o := local("install")(t.Context(), c); len(o.Errors) != 0 {
		t.Fatal(o)
	}
	lock, err := os.ReadFile(c.Args[1] + "/bun.lock")
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{"", "sha512-", "app", "file:./old.tgz", "dep@./old.tgz"} {
		t.Run(change, func(t *testing.T) {
			c := guard("install")(t, []byte(original)).Call
			if change != "" {
				modified := strings.Replace(string(lock), change, "different", 1)
				if modified == string(lock) {
					t.Fatal("fixture did not change")
				}
				put(t, c.Args[0]+"/bun.lock", modified)
				rejectLocal(t, c)
			} else {
				put(t, c.Args[0]+"/bun.lock", string(lock))
				if o := local("install")(t.Context(), c); len(o.Errors) != 0 {
					t.Fatal(o)
				}
			}
		})
	}
}
