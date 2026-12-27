package client

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Mode is what perl-rename does with each file.
type Mode int

// The modes of the tool.
const (
	Rename Mode = iota
	Copy
	Link
	Replace
	Git
)

const (
	planTimeout = time.Minute
	planOutput  = 16_000_000
)

// Client runs perl-rename.
type Client struct{ Manifest []byte }

// Request is one call. Suffix ends the backup names of Replace, and backups are numbered without HasSuffix.
type Request struct {
	Rule   Rule
	Files  []string
	Mode   Mode
	Suffix string
	// HasSuffix tells an empty Suffix from an absent one.
	HasSuffix, Force bool
}

// Change is one file whose name changes. Backup is the name that keeps the replaced file.
type Change struct {
	From, To, Backup string
	Occupied         bool
	source, old      fs.FileInfo
	folder, index    int
}

// Plan is what a run does.
type Plan struct {
	Changes             []Change
	Unchanged, Occupied int
	request             Request
	expression          string
	folders             []folder
}

// folder is one directory of the inputs. Two spellings of one directory share it.
type folder struct {
	prefix string
	info   fs.FileInfo
}

func (c Client) program(args []string) wrap.Program {
	return wrap.Program{
		Name: "perl-rename", Args: args, Manifest: c.Manifest,
		Env: map[string]string{
			"LC_ALL": "C", "PERL5OPT": "", "PERL5LIB": "", "PERLLIB": "",
			"VERSION_CONTROL": "", "RENAME_VERSION_CONTROL": "", "SIMPLE_BACKUP_SUFFIX": "",
		},
	}
}

func (c Client) run(ctx context.Context, call provider.Call, p wrap.Program, rule Rule) ([]byte, error) {
	ended, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return nil, &WrapError{Outcome: *problem}
	}
	// The tool exits 0 after a failed copy, link, or rename. Then only stderr tells.
	if ended.Exit != 0 || len(ended.Stderr) != 0 {
		return nil, failure(ended.Stderr, rule)
	}
	return ended.Stdout, nil
}

func (r Request) arguments(expression string, files []string, plan bool) []string {
	var args []string
	if plan {
		args = append(args, "-n")
	}
	args = append(args, "-v")
	switch r.Mode {
	case Copy:
		args = append(args, "-c")
	case Link:
		args = append(args, "-l")
	case Replace:
		args = append(args, "-b", "-f")
		if !r.HasSuffix {
			args = append(args, "-V", "numbered")
		} else {
			args = append(args, "--suffix="+r.Suffix)
		}
	}
	args = append(args, "--", expression)
	for _, file := range files {
		args = append(args, toolPath(file))
	}
	return args
}

// toolPath starts each path with a slash or a dot, so no name looks like an option or like another line of the tool.
func toolPath(path string) string {
	if strings.HasPrefix(path, "/") {
		return path
	}
	return "./" + path
}

// callerPath gives a path that the tool prints the form that the caller chose for from.
func callerPath(path, from string) string {
	if strings.HasPrefix(from, "/") {
		return path
	}
	return strings.TrimPrefix(path, "./")
}

// Plan checks the call and asks the tool for the new names. It changes nothing.
func (c Client) Plan(ctx context.Context, call provider.Call, r Request) (Plan, error) {
	p := Plan{request: r}
	if _, problem := wrap.Check(ctx, call, c.program(nil)); problem != nil {
		return p, &WrapError{Outcome: *problem}
	}
	var err error
	if p.expression, err = r.Rule.expression(); err != nil {
		return p, err
	}
	if r.HasSuffix && (r.Suffix == "" || !plain(r.Suffix) || strings.Contains(r.Suffix, "/")) {
		return p, usage("suffix", "invalid --backup-suffix value")
	}
	inputs, err := p.inputs()
	if err != nil {
		return p, err
	}
	program := c.program(r.arguments(p.expression, r.Files, true))
	program.Timeout, program.OutputLimit = planTimeout, planOutput
	if len(r.Files) == 1 {
		program.Input = r.Files[0]
	}
	listing, err := c.run(ctx, call, program, r.Rule)
	if err != nil {
		return p, err
	}
	if p.Changes, err = parse(listing, inputs, r.Mode); err != nil {
		return p, err
	}
	p.Unchanged = len(inputs) - len(p.Changes)
	return p, p.checkTargets(inputs)
}

// inputs checks each file before the tool sees it.
func (p *Plan) inputs() ([]Change, error) {
	if len(p.request.Files) == 0 {
		return nil, usage("input", "give one file or more")
	}
	var inputs []Change
	seen := map[key]bool{}
	for _, path := range p.request.Files {
		prefix, name := filepath.Split(path)
		if !plain(path) || name == "" || name == "." || name == ".." {
			return nil, usage("input", "a file name is empty, not UTF-8, or holds a control character")
		}
		info, err := os.Lstat(path)
		if err != nil {
			return nil, fileError(path, err)
		}
		if !info.Mode().IsRegular() {
			return nil, usage("input", "not a regular file: "+path)
		}
		if p.request.Mode == Copy {
			if err := platform.CheckRegularInput(path); err != nil {
				return nil, fileError(path, err)
			}
		}
		index, err := p.folder(prefix)
		if err != nil {
			return nil, fileError(path, err)
		}
		if seen[key{index, name}] {
			return nil, usage("input", "the same file appears twice: "+path)
		}
		seen[key{index, name}] = true
		inputs = append(inputs, Change{From: path, source: info, folder: index})
	}
	return inputs, nil
}

func (p *Plan) folder(prefix string) (int, error) {
	path := prefix
	if path == "" {
		path = "."
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	for i, known := range p.folders {
		if os.SameFile(known.info, info) {
			return i, nil
		}
	}
	p.folders = append(p.folders, folder{prefix, info})
	return len(p.folders) - 1, nil
}
