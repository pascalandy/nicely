// Package client isolates mise state and publishes only requested artifacts.
package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Plan owns one private project and its mise state.
type Plan struct {
	Output        string
	root, project string
	program       wrap.Program
}

// Close discards even partial installations and task history.
func (p Plan) Close() { _ = os.RemoveAll(p.root) }

func problem(c provider.Call, code contract.Code, msg, hint string) *contract.Outcome {
	o := provider.Fail(c, code, "mise."+msg, "mise."+hint, nil)
	return &o
}

func failed(c provider.Call) *contract.Outcome {
	return problem(c, contract.Runtime, "failed", "retry")
}

func bad(c provider.Call) *contract.Outcome { return problem(c, "MISE_INVALID_INPUT", "bad", "fix") }

func occupied(c provider.Call) *contract.Outcome {
	if c.Flags["force"] != "true" {
		return problem(c, contract.ConfirmationRequired, "occupied", "new")
	}
	return problem(c, "MISE_OCCUPIED", "occupied", "new")
}

func environment(root string) map[string]string {
	env := map[string]string{}
	for _, entry := range os.Environ() {
		k, _, _ := strings.Cut(entry, "=")
		env[k] = ""
	}
	env["PATH"] = os.Getenv("PATH")
	for _, k := range strings.Fields("HOME TMPDIR XDG_CONFIG_HOME XDG_CACHE_HOME XDG_DATA_HOME XDG_BIN_HOME XDG_STATE_HOME XDG_RUNTIME_DIR MISE_DATA_DIR MISE_STATE_DIR MISE_CACHE_DIR MISE_CONFIG_DIR") {
		env[k] = filepath.Join(root, k)
	}
	env["MISE_CEILING_PATHS"] = root
	env["MISE_OFFLINE"] = "1"
	env["MISE_AUTO_INSTALL"] = "false"
	env["MISE_NO_UPDATE_NOTIFIER"] = "1"
	env["MISE_COLOR"] = "0"
	env["MISE_EXPERIMENTAL"] = "1"
	return env
}

var (
	name     = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)
	taskName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_:-]*$`)
	release  = regexp.MustCompile(`^[0-9]+(\.[0-9]+){1,3}$`)
)

func regular(path string) bool {
	st, err := os.Lstat(path)
	return err == nil && st.Mode().IsRegular() && st.Size() > 0 && st.Size() <= 8<<20 && platform.CheckRegularInput(path) == nil
}

// Keep the caller's path intact so the OS resolves symlinks before "..".
func pluginScript(dir, file string) string {
	return dir + "/bin/" + file
}

func valid(c provider.Call) bool {
	a := c.Args
	switch c.Path {
	case "mise version", "mise manual", "mise registry", "mise backends":
		return len(a) == 0
	case "mise list", "mise where", "mise exec":
		return len(a) == 3 && name.MatchString(a[0]) && regular(a[1])
	case "mise install-into":
		return len(a) == 4 && name.MatchString(a[0]) && release.MatchString(a[1]) && a[2] != "" && regular(pluginScript(a[2], "install")) && regular(pluginScript(a[2], "list-all"))
	case "mise tasks info", "mise tasks deps", "mise tasks plan", "mise run":
		return len(a) == 3 && regular(a[0]) && taskName.MatchString(a[1])
	default:
		return len(a) == 2 && regular(a[0])
	}
}

// Prepare checks paths and prerequisites without loading project content.
func Prepare(ctx context.Context, c provider.Call, m []byte) (Plan, *contract.Outcome) {
	root, err := os.MkdirTemp("", "ncly-mise-")
	if err != nil {
		return Plan{}, failed(c)
	}
	p := Plan{root: root, project: filepath.Join(root, "project"), program: wrap.Program{Name: "mise", Manifest: m, Timeout: 30 * time.Second, Env: environment(root)}}
	ok := false
	defer func() {
		if !ok {
			p.Close()
		}
	}()
	for _, d := range []string{p.project, p.program.Env["HOME"], p.program.Env["TMPDIR"]} {
		if os.Mkdir(d, 0o700) != nil {
			return Plan{}, failed(c)
		}
	}
	found, issue := wrap.Check(ctx, c, p.program)
	if issue != nil {
		return Plan{}, issue
	}
	p.program.Env["PATH"] = filepath.Dir(found.Path) + ":/usr/bin:/bin"
	if !valid(c) {
		return Plan{}, bad(c)
	}
	if len(c.Args) > 0 {
		p.Output = c.Args[len(c.Args)-1]
		_, leaf := filepath.Split(p.Output)
		if p.Output == "-" || leaf == "" || leaf == "." || leaf == ".." {
			return Plan{}, bad(c)
		}
		if _, err := os.Lstat(p.Output); err == nil {
			return Plan{}, occupied(c)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return Plan{}, bad(c)
		}
		if (platform.FileOutput{Path: p.Output}).Check() != nil {
			return Plan{}, bad(c)
		}
	}
	ok = true
	return p, nil
}
