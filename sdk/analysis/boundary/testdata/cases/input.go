package cases

import (
	environment "os"
	"os/exec"
	path "path/filepath"
	"syscall"

	"github.com/pascalandy/nicely/sdk/runner"
)

func child(cmd *exec.Cmd) {
	_ = runner.Program{Env: environment.Environ()} // want "raw child environment"
	cmd.Env = syscall.Environ()                    // want "raw child environment"
	cmd.Env = runner.Environ(environment.Environ(), nil)
	_ = struct{ Env []string }{Env: environment.Environ()}
}

func lookup(name string) {
	_, _ = environment.Stat(name)
	dir, _ := path.Split(name)
	_, _ = path.Split(path.Clean(name))               // want "cleaning before"
	_, _ = environment.ReadDir(path.Clean(dir + ".")) // want "cleaning before"
	_ = path.WalkDir(name+"/", nil)                   // want "walk cleans"
	_, _ = path.Split(name)
	_, _ = environment.ReadDir(name + ".")
	_ = path.WalkDir(name, nil)
	_ = path.Walk(name+"/", nil) // want "walk cleans"
	_ = path.WalkDir(name+"/subdir", nil)
	_, _ = environment.ReadDir(path.Clean(dir + "subdir"))
	_, _ = environment.ReadDir(path.Clean(name + "."))
	_ = path.Clean(name) == name
}

func appended(cmd *exec.Cmd) {
	cmd.Env = append(environment.Environ(), "LC_ALL=C")              // want "raw child environment"
	cmd.Env = append([]string{"LC_ALL=C"}, environment.Environ()...) // want "raw child environment"
	raw := syscall.Environ()
	cmd.Env = append([]string{}, raw...) // want "raw child environment"
	var inherited []string = environment.Environ()
	_ = runner.Program{Env: inherited} // want "raw child environment"
	filtered := runner.Environ(environment.Environ(), nil)
	cmd.Env = append(filtered, "LC_ALL=C")
	changed := environment.Environ()
	changed = runner.Environ(changed, nil)
	cmd.Env = changed
}

func bookDir(name string) {
	_, _ = environment.Lstat(path.Clean(name))
	_, _ = path.Split(path.Clean(name))
	_, _ = environment.ReadDir(path.Clean(name))
}
