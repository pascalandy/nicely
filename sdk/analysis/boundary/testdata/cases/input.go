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
	_, _ = path.Split(path.Clean(name))                // want "cleaning before"
	_, _ = environment.ReadDir(path.Clean(name + ".")) // want "cleaning before"
	_ = path.WalkDir(name+"/", nil)                    // want "walk cleans"
	_, _ = path.Split(name)
	_, _ = environment.ReadDir(name + ".")
	_ = path.WalkDir(name, nil)
	_ = path.Clean(name) == name
}
