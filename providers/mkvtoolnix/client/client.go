// Package client runs mkvmerge through sdk/wrap, and checks what mkvmerge reads and writes.
package client

import (
	"bytes"
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	program = "mkvmerge"
	// captureLimit bounds what the client keeps in memory, such as the list of 8783 languages.
	captureLimit = 64 << 20
)

// Client holds the manifest that declares mkvmerge.
type Client struct{ Manifest []byte }

// environment sets a locale with UTF-8, because mkvmerge drops each other letter in the C locale.
// It stops when the locale does not exist, and each system names one. An empty value removes a variable.
func environment() map[string]string {
	locale := "C.UTF-8"
	if runtime.GOOS == "darwin" {
		locale = "en_US.UTF-8"
	}
	env := map[string]string{"LC_ALL": locale, "LANGUAGE": ""}
	for _, name := range []string{"MKVMERGE", "MKVTOOLNIX", "MTX"} {
		env[name+"_DEBUG"], env[name+"_ENGAGE"] = "", ""
	}
	return env
}

func (c Client) program(input string, args ...string) wrap.Program {
	return wrap.Program{Name: program, Args: args, Manifest: c.Manifest, Input: input, Env: environment(), OutputLimit: captureLimit}
}

func (c Client) check(ctx context.Context, call provider.Call) error {
	if _, problem := wrap.Check(ctx, call, c.program("")); problem != nil {
		return &WrapError{*problem}
	}
	return nil
}

func (c Client) exec(ctx context.Context, call provider.Call, input string, args ...string) (wrap.Ended, error) {
	ended, problem := wrap.Exec(ctx, call, c.program(input, args...))
	if problem != nil {
		return ended, &WrapError{*problem}
	}
	return ended, nil
}

// mux writes one or more Matroska files, and gives the warnings of mkvmerge.
func (c Client) mux(ctx context.Context, call provider.Call, input, output string, args []string) ([]string, error) {
	ended, err := c.exec(ctx, call, input, append([]string{"--gui-mode", "--output", pathArg(output)}, args...)...)
	if err != nil {
		return nil, err
	}
	return messages(ended, input)
}

// messages reads the lines that --gui-mode marks. mkvmerge prints them on stdout.
func messages(ended wrap.Ended, input string) ([]string, error) {
	const failure, warning = "#GUI#error ", "#GUI#warning "
	var warnings []string
	for line := range bytes.Lines(ended.Stdout) {
		text := strings.TrimSpace(string(line))
		if detail, found := strings.CutPrefix(text, failure); found {
			return nil, mapFailure(detail, input)
		}
		if detail, found := strings.CutPrefix(text, warning); found {
			warnings = append(warnings, detail)
		}
	}
	// Exit 1 always comes with a warning, and exit 2 with an error.
	if ended.Exit == 0 || ended.Exit == 1 && len(warnings) > 0 {
		return warnings, nil
	}
	return nil, errFailed
}

// pathArg gives a path that mkvmerge never reads as an option, an option file, or one of its operators: + = ( [.
func pathArg(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return "./" + path
}

// textArg escapes a text that starts with @, which names an option file.
func textArg(text string) string {
	if strings.HasPrefix(text, "@") {
		return "@" + text
	}
	return text
}

func checkInput(path string) error {
	if !utf8.ValidString(path) {
		return invalid("input", "the path is not UTF-8 text")
	}
	if err := platform.CheckRegularInput(path); err != nil {
		return invalid("input", "%s", err)
	}
	return nil
}
