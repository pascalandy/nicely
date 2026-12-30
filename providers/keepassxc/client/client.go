// Package client calls KeePassXC without exposing passwords in process arguments.
package client

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	Exists     contract.Code = "KEEPASSXC_OUTPUT_EXISTS"
	Unlock     contract.Code = "KEEPASSXC_UNLOCK_FAILED"
	Missing    contract.Code = "KEEPASSXC_NOT_FOUND"
	Collision  contract.Code = "KEEPASSXC_NAME_EXISTS"
	Empty      contract.Code = "KEEPASSXC_EMPTY_ATTACHMENT"
	Incomplete contract.Code = "KEEPASSXC_INCOMPLETE_XML"
)

type Failure struct{ Code contract.Code }

func (f Failure) Error() string { return string(f.Code) }

var (
	invalid = Failure{contract.UsageInvalid}
	broken  = Failure{contract.Runtime}
)

type Client struct {
	ctx                       context.Context
	path, job, password, next string
	args, env                 []string
	Output                    platform.FileOutput
	scratch                   string
	Stats                     Stats
	imported                  *tree
}
type Result struct {
	Value string
	Count int
}

func New(ctx context.Context, call provider.Call, manifest []byte) (*Client, *contract.Outcome) {
	set := map[string]string{"LC_ALL": "C"}
	check, stop := wrap.Check(ctx, call, wrap.Program{Name: "keepassxc-cli", Manifest: manifest, Env: set})
	if stop != nil {
		return nil, stop
	}
	return &Client{ctx: ctx, path: check.Path, job: strings.TrimPrefix(call.Path, "keepassxc "), args: call.Args, env: runner.Environ(os.Environ(), set)}, nil
}

func password(path string) (string, error) {
	if platform.CheckRegularInput(path) != nil {
		return "", invalid
	}
	f, err := os.Open(path)
	if err != nil {
		return "", invalid
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, 4099))
	s := strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
	if err != nil || len(s) == 0 || len(s) > 4096 || !utf8.ValidString(s) || strings.ContainsAny(s, "\x00\n\r") {
		return "", invalid
	}
	return s + "\n", nil
}

func (c *Client) Prepare(file string) error {
	if c.job == "generate" || c.job == "diceware" {
		return nil
	}
	var err error
	c.password, err = password(file)
	if err != nil {
		return err
	}
	if c.job == "estimate" {
		return nil
	}
	for _, arg := range c.args {
		if arg == "" || strings.ContainsAny(arg, "\x00\r\n") {
			return invalid
		}
	}
	inputs := []string{file}
	if c.job != "db-create" {
		inputs = append(inputs, c.args[0])
	}
	switch c.job {
	case "db-info", "ls", "search", "show", "show-attachments", "show-totp", "merge-preview":
	default:
		c.Output.Path = c.args[len(c.args)-1]
		c.args = c.args[:len(c.args)-1]
	}
	switch c.job {
	case "db-edit":
		c.next, err = password(c.args[1])
		if err != nil {
			return err
		}
		inputs = append(inputs, c.args[1])
	case "merge", "merge-preview":
		inputs = append(inputs, c.args[1])
	case "attachment-import":
		inputs = append(inputs, c.args[3])
	}
	for _, path := range inputs {
		if platform.CheckRegularInput(path) != nil || platform.CheckDistinctPaths(path, c.Output.Path) != nil {
			return invalid
		}
	}
	if c.job != "db-create" && c.job != "import" && invalidDatabase(c.args[0]) {
		return invalid
	}
	if (c.job == "merge" || c.job == "merge-preview") && invalidDatabase(c.args[1]) {
		return invalid
	}
	if c.job == "import" {
		raw, err := os.ReadFile(c.args[0])
		if err != nil {
			return invalid
		}
		c.imported, err = decodeTree(raw, true)
		if err != nil {
			return err
		}
	}
	if c.job == "edit" && strings.Contains(c.args[2], "/") {
		return invalid
	}
	if (c.job == "add" || c.job == "mkdir") && (strings.HasSuffix(c.args[1], "/") || strings.Contains(c.args[1], "//")) {
		return invalid
	}
	if c.job == "rmdir" && strings.Trim(c.args[1], "/") == "" {
		return invalid
	}
	if c.Output.Path != "" {
		if err := c.Output.Check(); errors.Is(err, fs.ErrExist) {
			return Failure{Exists}
		} else if err != nil {
			return invalid
		}
	}
	return nil
}

// These anchored shapes come from the failure experiments in intake.toml and sources/{errors,attachment-runs}.txt.
var diagnostics = []struct {
	prefix, contains, suffix string
	code                     contract.Code
}{
	{prefix: "Error while reading the database: Invalid credentials were provided", code: Unlock},
	{prefix: "Error while reading the database: Failed to read database file", code: contract.UsageInvalid},
	{prefix: "Error while reading the database:", code: contract.UsageInvalid},
	{prefix: "Could not find entry with path ", code: Missing},
	{prefix: "No results for that search term", code: Missing},
	{prefix: "Could not find group with path ", code: Missing},
	{prefix: "Could not find attachment with name ", code: Missing},
	{prefix: "ERROR: unknown attribute ", code: Missing},
	{prefix: "Entry with path ", suffix: " has no TOTP set up.", code: Missing},
	{prefix: "Group ", suffix: " not found.", code: Missing},
	{prefix: "Entry ", suffix: " not found.", code: Missing},
	{prefix: "Could not create entry with path ", code: Collision},
	{prefix: "Group ", suffix: " already exists!", code: Collision},
	{prefix: "Attachment ", contains: " already exists for entry ", code: Collision},
}

func classifyDiagnostic(stderr []byte, args []string) contract.Code {
	for raw := range strings.SplitSeq(string(stderr), "\n") {
		line := stripPrompts(raw, args)
		if line == "" {
			continue
		}
		for _, d := range diagnostics {
			rest, ok := strings.CutPrefix(line, d.prefix)
			if !ok {
				continue
			}
			if d.suffix != "" && !strings.HasSuffix(rest, d.suffix) {
				continue
			}
			if d.contains != "" && !strings.Contains(rest, d.contains) {
				continue
			}
			return d.code
		}
	}
	return contract.Runtime
}

func stripPrompts(line string, args []string) string {
	for {
		line = strings.TrimSpace(line)
		if line == "" {
			return ""
		}
		if rest, ok := strings.CutPrefix(line, "Enter password to encrypt database (optional):"); ok {
			line = rest
			continue
		}
		if rest, ok := strings.CutPrefix(line, "Repeat password:"); ok {
			line = rest
			continue
		}
		var rest string
		var ok bool
		if rest, ok = strings.CutPrefix(line, "Enter password to unlock "); !ok {
			rest, ok = strings.CutPrefix(line, "Insert password to unlock ")
		}
		if !ok {
			return line
		}
		if next, stripped := cutArgPrompt(rest, args); stripped {
			line = next
			continue
		}
		if strings.HasSuffix(line, ":") {
			return ""
		}
		return line
	}
}

func cutArgPrompt(rest string, args []string) (string, bool) {
	best := -1
	for _, arg := range args {
		for _, cand := range []string{arg, strings.TrimPrefix(arg, "./")} {
			if cand != "" && len(cand) > best && strings.HasPrefix(rest, cand+":") {
				best = len(cand)
			}
		}
	}
	if best < 0 {
		return "", false
	}
	return rest[best+1:], true
}

// wrap.Run closes stdin. Only runner receives the finite password lines.
func (c *Client) run(input string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(c.ctx, 45*time.Second)
	defer cancel()
	out, diag := runner.Capture{Limit: 64 << 20}, runner.Capture{Limit: wrap.OutputLimit}
	r, err := runner.Run(ctx, runner.Program{Path: c.path, Args: args, Env: c.env, Stdin: strings.NewReader(input), Stdout: &out, Stderr: &diag})
	if err != nil || ctx.Err() != nil || r.Signal != nil || out.Over() || diag.Over() {
		return nil, broken
	}
	if r.Exit != 0 {
		return nil, Failure{classifyDiagnostic(diag.Bytes(), args)}
	}
	return out.Bytes(), nil
}

func (c *Client) Signal() contract.Outcome {
	return contract.Outcome{Signal: contract.StopSignal(runner.SignalOf(c.ctx))}
}
