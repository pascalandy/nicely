package client

import (
	"context"
	"os"
	"strconv"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// reportLimit bounds the JSON tree that one measure keeps.
const reportLimit = 64_000_000

// Client runs dust through sdk/wrap.
type Client struct {
	Manifest []byte
}

// Operation selects what dust measures.
type Operation struct {
	// Flags are the dust flags that select the result.
	Flags []string
	// Plain marks a number without the unit B, as --filecount prints it.
	Plain bool
	// Kind drops the entries of the other kind, which dust still shows.
	Kind Kind
}

// Kind is the kind of path that an operation keeps.
type Kind int

// The kinds. dust shows an empty folder with --only-file, and a file directly
// under a measured path with --only-dir.
const (
	AnyKind Kind = iota
	FileKind
	FolderKind
)

// The operations of dust.
var (
	DiskUsage = Operation{}
	FileCount = Operation{Flags: []string{"--filecount"}, Plain: true}
	FileTypes = Operation{Flags: []string{"--file-types"}}
	OnlyFiles = Operation{Flags: []string{"--only-file"}, Kind: FileKind}
	OnlyDirs  = Operation{Flags: []string{"--only-dir"}, Kind: FolderKind}
)

// NewestTime reads the newest time of kind a, c, or m.
func NewestTime(kind string) Operation {
	return Operation{Flags: []string{"--filetime=" + kind}}
}

// Query selects what to measure. Its zero value measures the current folder.
type Query struct {
	Paths []string
	// ListFile names more paths, separated by newlines, or by NUL bytes with NulList.
	ListFile string
	NulList  bool
	// IgnoreFile holds one regular expression per line.
	IgnoreFile string
	// Switches holds the long names of the dust switches to set.
	Switches []string
	// Values holds the dust options that take a value, in order.
	Values [][2]string
	// Limit bounds the entries of the report.
	Limit int
}

func (q Query) follows() bool {
	for _, name := range q.Switches {
		if name == "dereference-links" {
			return true
		}
	}
	return false
}

// args builds the call. Each value stays in the word of its option, and the
// paths follow "--", so no input of the caller becomes an option. The unit b
// keeps exact sizes, and full paths keep dust from decorating a name.
func (q Query) args(op Operation) []string {
	args := []string{
		"--output-json", "--output-format=b", "--no-progress", "--full-paths", "--print-errors",
		"--number-of-lines=" + strconv.Itoa(q.Limit),
	}
	args = append(args, op.Flags...)
	for _, name := range q.Switches {
		args = append(args, "--"+name)
	}
	for _, option := range q.Values {
		args = append(args, "--"+option[0]+"="+option[1])
	}
	if q.IgnoreFile != "" {
		args = append(args, "--ignore-all-in-file="+platform.FileArg(q.IgnoreFile))
	}
	if q.ListFile != "" {
		name := "--files-from="
		if q.NulList {
			name = "--files0-from="
		}
		args = append(args, name+platform.FileArg(q.ListFile))
	}
	return append(append(args, "--"), q.Paths...)
}

// program hides the config files of the user, because each of their keys can
// change the result. Nothing exists under the null device.
func (c Client) program(args []string) wrap.Program {
	return wrap.Program{
		Name: "dust", Args: args, OutputLimit: reportLimit, Manifest: c.Manifest,
		Env: map[string]string{"HOME": os.DevNull, "XDG_CONFIG_HOME": os.DevNull},
	}
}

// Measure runs one operation and returns its typed report.
func (c Client) Measure(ctx context.Context, call provider.Call, q Query, op Operation) (Report, error) {
	if _, problem := wrap.Check(ctx, call, c.program(nil)); problem != nil {
		return Report{}, &WrapOutcomeError{Outcome: *problem}
	}
	if err := q.checkInputs(); err != nil {
		return Report{}, err
	}
	args := q.args(op)
	for _, arg := range args {
		if !utf8.ValidString(arg) {
			return Report{}, Usage("not_utf8", arg)
		}
	}
	ended, problem := wrap.Exec(ctx, call, c.program(args))
	if problem != nil {
		return Report{}, &WrapOutcomeError{Outcome: *problem}
	}
	if ended.Exit != 0 {
		return Report{}, mapStderr(ended.Stderr)
	}
	problems, known := scanProblems(ended.Stderr)
	if !known {
		// dust ignores an invalid size and exits 0, so its message decides.
		return Report{}, mapStderr(ended.Stderr)
	}
	report, err := parse(ended.Stdout, op, q.Limit)
	if err != nil {
		return Report{}, err
	}
	report.Problems = problems
	if op.Kind != AnyKind {
		report.keep(op.Kind, q.follows())
	}
	return report, nil
}
