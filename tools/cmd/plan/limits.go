package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

type change struct {
	path     string
	old, new []byte
}

type limitRule func(change) bool

// D081 keeps these generated records whole. TestLimitsMigration reproduces them from the pinned historical decisions.
var migrationDigests = map[string]string{
	"providers/autoeditor/inventory.toml":       "2ef5bb6611693040e4774cd12bbd12ae7f3307a943833e5901ed59543a698f45",
	"providers/autoeditor/source-progress.toml": "76dc3cd530fbad480c19c9dac2baf266227f4b5ab98960987e291ca3a4a4e2b6",
	"providers/ffmpeg/inventory.toml":           "07bcd5011aa42d5212e9ba41312083f2ac29ad69d2146b7302197c6d38c7b144",
	"providers/ffmpeg/source-progress.toml":     "27048e50f64a44cd1239af94913ecfce406dfede5f112496a0a648b48308fba5",
	"providers/handbrake/inventory.toml":        "04739605e828cf857985067d569399b6ed18ba3a00bf59cd7f3448c7c577469e",
	"providers/handbrake/source-progress.toml":  "defd015139217cbe300891744927f8da67eea8ceea618194c21767e1b609720d",
	"providers/mpv/inventory.toml":              "6822b5a2c851b378a32cdde795805a904fcc3aba816024019848099ba6052db8",
	"providers/mpv/source-progress.toml":        "5e8fa1cf25838f718a8b1f3f4a1a24e979139a6f12ef9775f30d5470d048533a",
	"providers/qpdf/inventory.toml":             "5ef3e8a7cfed7ba7ee31a730dfab2979165d5eb1464eba7e3b9e64e8646a6781",
	"providers/qpdf/source-progress.toml":       "b94937489cd71d0b18ee84594189a97c530788e303b7911de2b44f3fb8adf544",
}

func exceedsLimit(c change, maxBytes int) bool {
	if len(c.new) <= maxBytes {
		return false
	}
	if pin, ok := migrationDigests[c.path]; ok {
		return fmt.Sprintf("%x", sha256.Sum256(c.new)) != pin
	}
	return c.old == nil || len(c.new) > len(c.old)
}

var skipped = []limitRule{
	// The go command writes go.sum and go.mod.
	func(c change) bool { return path.Base(c.path) == "go.sum" || path.Base(c.path) == "go.mod" },
	// Archives keep the text of their time.
	func(c change) bool { return strings.HasPrefix(c.path, "docs/archived/") },
	// Rolling-wave plans in plan/ follow their own skill templates and word limits. See D085.
	func(c change) bool { return strings.HasPrefix(c.path, "plan/") },
	// Text of a provider, in the contract, asks for one catalog per language.
	func(c change) bool {
		return path.Base(path.Dir(c.path)) == "locales" && path.Ext(c.path) == ".toml"
	},
	// The tool graph is one file, so that the whole graph reads in one place. See D079.
	func(c change) bool { return c.path == "docs/tool-graph/graph.toml" },
	// The intake record, the progress record, and the manifest of a provider grow with its tool.
	// Each stays one file: the provider review reads each record whole (D081), and the host reads the manifest whole (D082).
	func(c change) bool {
		parts := strings.Split(c.path, "/")
		return len(parts) == 3 && parts[0] == "providers" &&
			(parts[2] == "intake.toml" || parts[2] == "progress.toml" || parts[2] == "manifest.toml")
	},
	// The live plan of a provider holds its fixtures in base64. The runner reads it from that one path. See D081.
	func(c change) bool {
		parts := strings.Split(c.path, "/")
		return len(parts) == 3 && parts[0] == "providers" && parts[2] == "live.json"
	},
	// A new inventory must retain the complete upstream record.
	func(c change) bool {
		parts := strings.Split(c.path, "/")
		return len(parts) == 3 && parts[0] == "providers" && parts[1] != "" &&
			parts[2] == "inventory.toml" && migrationDigests[c.path] == ""
	},
	// Generators own generated Go files.
	func(c change) bool {
		if path.Ext(c.path) != ".go" {
			return false
		}
		content := c.new
		if content == nil {
			content = c.old
		}
		return generated(content)
	},
	// Binary files hold no agent prose.
	func(c change) bool {
		content := c.new
		if content == nil {
			content = c.old
		}
		return migrationDigests[c.path] == "" && bytes.IndexByte(content[:min(8000, len(content))], 0) >= 0
	},
}

// generated asks go/ast, so the gate exempts exactly what the go command
// treats as generated. A file without a valid package clause is not generated.
// The header comes before the package clause, so the parse stops there. A deep
// or broken body cannot change the answer.
func generated(src []byte) bool {
	file, _ := parser.ParseFile(token.NewFileSet(), "", src, parser.PackageClauseOnly|parser.ParseComments)
	return ast.IsGenerated(file)
}

const agentsSizeFix = `AGENTS.md only routes an agent to the files it must read. Move the text you added to the file that owns it, as the row "Where does a new rule go?" in "Find what you need" says, and leave a link in its place.`

const sizeFix = `Split each file in its own commit, with no change of behavior, then commit your change:
- Move each responsibility to a file of its own beside it. A test file follows the file it tests
- Markdown: move whole sections to files in a folder named after the file, such as contract/ for contract.md. Keep the opening in the file, and link each moved section. ` + "`just test`" + ` lists the links to fix
Do not delete comments or text to make room.`

// savedSource exempts a file that the inventory of its provider declares as a saved source.
// The inventory pins each declared source by its hash. Any other file keeps the limits.
// The inventory comes from where the checked bytes come from: the working tree, or the index.
func savedSource(root string, worktree bool) limitRule {
	return func(c change) bool {
		parts := strings.Split(c.path, "/")
		// A pinned historical record keeps its hash check, even when an inventory declares it.
		if len(parts) < 3 || parts[0] != "providers" || migrationDigests[c.path] != "" {
			return false
		}
		name := path.Join("providers", parts[1], "inventory.toml")
		var data []byte
		var err error
		if worktree {
			data, err = readWorktreeFile(root, name)
		} else {
			data, err = limitsGit(root, "show", ":./"+name)
		}
		var inventory struct {
			Sources []struct {
				Location string `toml:"location"`
			} `toml:"sources"`
		}
		if err != nil || toml.Unmarshal(data, &inventory) != nil {
			return false
		}
		location := strings.Join(parts[2:], "/")
		for _, source := range inventory.Sources {
			if source.Location == location {
				return true
			}
		}
		return false
	}
}

func runLimits(args []string) error {
	if len(args) != 1 && (len(args) != 3 || args[1] != "--base") {
		return errors.New("usage: plan limits <repository root> [--base <ref>]")
	}
	refs, old := []string{"--cached"}, "HEAD"
	worktree := len(args) == 3
	if worktree {
		base, err := limitsGit(args[0], "merge-base", args[2], "HEAD")
		if err != nil {
			return err
		}
		old = strings.TrimSpace(string(base))
		refs = []string{old}
	}
	changes, err := readChanges(args[0], refs, old, worktree)
	if err != nil {
		return err
	}
	problems, err := gapProblems(args[0], old, changes)
	if err != nil {
		return err
	}
	var size, agents, sentences bool
	previous := map[string]bool{}
	skipped := append(slices.Clone(skipped), savedSource(args[0], worktree))
	for _, c := range changes {
		if slices.ContainsFunc(skipped, func(r limitRule) bool { return r(c) }) {
			continue
		}
		for _, s := range extractSentences(c.path, c.old) {
			previous[s.text] = true
		}
	}
	for _, c := range changes {
		matches := func(r limitRule) bool { return r(c) }
		if slices.ContainsFunc(skipped, matches) {
			continue
		}
		cap := 2500
		if c.path == "AGENTS.md" {
			cap = 1250
		}
		if exceedsLimit(c, cap*4) {
			problem := fmt.Sprintf("%s holds %d tokens (bytes/4), more than %d", c.path, (len(c.new)+3)/4, cap)
			if c.old != nil && len(c.new) > len(c.old) {
				problem += fmt.Sprintf(", and the change grows it by %d bytes", len(c.new)-len(c.old))
			}
			problems = append(problems, problem)
			agents = agents || c.path == "AGENTS.md"
			if migrationDigests[c.path] != "" {
				problems = append(problems, "Regenerate the complete record from the verified baseline and check its SHA-256 under D081.")
			} else if c.path != "AGENTS.md" {
				size = true
			}
		}
		for _, s := range extractSentences(c.path, c.new) {
			if s.words > 25 && !previous[s.text] {
				sentences = true
				problems = append(problems, fmt.Sprintf("%s:%d holds a sentence of %d words, more than 25: %q", c.path, s.line, s.words, s.preview+" ..."))
			}
		}
	}
	if len(problems) == 0 {
		return nil
	}
	if worktree {
		base, err := limitsGit(args[0], "rev-parse", "--short", old)
		if err != nil {
			return err
		}
		count, err := limitsGit(args[0], "rev-list", "--count", old+"..HEAD")
		if err != nil {
			return err
		}
		context := fmt.Sprintf("limits: compared working tree with %s (%s), %s commits", strings.TrimSpace(string(base)), args[2], strings.TrimSpace(string(count)))
		problems = append([]string{context}, problems...)
	}
	for _, fix := range []struct {
		needed bool
		text   string
	}{{agents, agentsSizeFix}, {size, sizeFix}, {sentences, sentenceFix}} {
		if fix.needed {
			problems = append(problems, "\n"+fix.text)
		}
	}
	return errors.New(strings.Join(problems, "\n"))
}
