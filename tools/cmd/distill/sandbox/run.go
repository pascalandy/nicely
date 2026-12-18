package sandbox

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Run confines the command tree on the Linux author host. It never falls back to a host command.
// For curl only, supply the public HTTP fixture. Its Unix socket needs no host network access.
func (t *Trial) Run(ctx context.Context, service http.Handler, program string, args ...string) ([]byte, error) {
	if runtime.GOOS != "linux" || t.root == "" {
		return nil, errors.New("author isolation requires a prepared Linux trial and bubblewrap")
	}
	opts := []string{
		"--unshare-all", "--unshare-user", "--disable-userns", "--new-session", "--die-with-parent",
		"--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp",
		"--ro-bind", "/usr/lib", "/usr/lib", "--symlink", "usr/lib", "/lib", "--symlink", "usr/lib", "/lib64",
		"--symlink", "usr/bin", "/bin", "--ro-bind", "/usr/share/man", "/usr/share/man",
		"--bind", filepath.Join(t.root, "work"), "/work",
		"--ro-bind", filepath.Join(t.root, "origin.git"), "/origin.git",
		"--chdir", "/work/repo", "--setenv", "HOME", "/work/home",
		"--ro-bind", filepath.Join(t.root, "bin/just"), "/usr/bin/just",
		"--ro-bind", filepath.Join(t.root, "bin/yq"), "/usr/bin/yq",
		"--setenv", "PATH", "/usr/bin:/bin", "--setenv", "GOROOT", "/usr/lib/go",
	}
	tools := strings.Fields("sh bash cat mkdir cp ls rm mv chmod sed grep awk gzip git git-upload-pack go jq rg")
	if t.tool != "jq" && t.tool != "rg" {
		tools = append(tools, t.tool)
	}
	for _, name := range tools {
		path := "/usr/bin/" + name
		opts = append(opts, "--ro-bind", path, path)
	}
	if service != nil {
		if t.tool != "curl" {
			return nil, fmt.Errorf("no HTTP service permitted for %s", t.tool)
		}
		path := filepath.Join(t.root, "service.sock")
		dir, err := os.Open(t.root)
		if err != nil {
			return nil, err
		}
		defer func() { _ = dir.Close() }()
		// The descriptor path keeps the Unix socket address short while the socket stays in the private trial.
		listener, err := net.Listen("unix", fmt.Sprintf("/proc/self/fd/%d/service.sock", dir.Fd()))
		if err != nil {
			return nil, err
		}
		// The server closes only a listener that it already serves, and a short run can end before that.
		// Closing it here removes the socket while the descriptor path still resolves.
		defer func() { _ = listener.Close() }()
		server := &http.Server{Handler: service}
		defer func() { _ = server.Close() }()
		go func() { _ = server.Serve(listener) }()
		opts = append(opts, "--ro-bind", path, "/service.sock")
	}
	opts = append(opts, "--", program)
	cmd := exec.CommandContext(ctx, "/usr/bin/bwrap", append(opts, args...)...)
	cmd.Env = environment
	return cmd.CombinedOutput()
}
