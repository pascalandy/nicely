package skill

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// review.md is a document, so an edit of it must never run code in CI. The
// review test therefore runs no shell. vetSearch reads each command of the
// review as words, as bash would, and accepts only a read-only search:
//
//   - rg with only the options of rgOptions, a pattern, and paths in the
//     planted checkout
//   - awk with a program of approvedAwk, and paths in the planted checkout
//   - then, at most, a last stage sort -u, which the test does itself
//
// It refuses any other syntax of bash. Examples are a variable other than
// $P, a command substitution, a redirection, a glob, a ; or an &.

// rgOptions are the options of rg that a search of the review may give. Each
// one only changes what rg prints, or which files it reads.
// --glob, with its glob, is the other one.
var rgOptions = map[string]bool{"-n": true, "-i": true, "-o": true, "-l": true}

// approvedAwk holds each awk program that the review may run, with the
// reason that it only reads. A new program needs a review of its code here.
var approvedAwk = map[string]string{
	`/^\[/{exit} /^(domain|name)[ \t]*=/`: "it prints keys before the first table, with no system, getline, or redirection",
}

// search is one vetted command of the review: a program and its arguments,
// and whether the test sorts its lines and drops repeats.
type search struct {
	program string
	args    []string
	unique  bool
}

// shellToken is one word or an unquoted pipe from shellWords.
type shellToken struct {
	text string
	pipe bool
}

// vetSearch returns the search that command runs, or an error that names
// what it refuses. command holds the placeholders of the review already
// filled, and $P stands for providers/demo.
func vetSearch(command string) (search, error) {
	tokens, err := shellWords(command)
	if err != nil {
		return search{}, err
	}
	stages := [][]string{nil}
	for _, tok := range tokens {
		if tok.pipe {
			stages = append(stages, nil)
			continue
		}
		stages[len(stages)-1] = append(stages[len(stages)-1], tok.text)
	}
	if slices.ContainsFunc(stages, func(stage []string) bool { return len(stage) == 0 }) {
		return search{}, errors.New("a stage of its pipe is empty")
	}
	s := search{program: stages[0][0]}
	switch {
	case len(stages) == 2 && slices.Equal(stages[1], []string{"sort", "-u"}):
		s.unique = true
	case len(stages) > 1:
		return search{}, errors.New("its only stage after the search may be sort -u")
	}
	args := stages[0][1:]
	switch s.program {
	case "rg":
		s.args, err = vetRg(args)
	case "awk":
		s.args, err = vetAwk(args)
	default:
		err = fmt.Errorf("%s is not rg or awk", s.program)
	}
	return s, err
}

// vetRg returns the arguments of rg for args: --no-config, the options, the
// pattern after --regexp, and the paths after --.
func vetRg(args []string) ([]string, error) {
	var opts, rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		glob, isGlob := strings.CutPrefix(a, "--glob=")
		switch {
		case !strings.HasPrefix(a, "-"):
			rest = append(rest, a)
		case isGlob:
			opts = append(opts, "--glob="+glob)
		case a == "--glob" && i+1 < len(args):
			i++
			opts = append(opts, "--glob="+args[i])
		case rgOptions[a]:
			opts = append(opts, a)
		default:
			return nil, fmt.Errorf("rg gets the option %s, which is not one of -n, -i, -o, -l, --glob", a)
		}
	}
	if len(rest) == 0 {
		return nil, errors.New("rg gets no pattern")
	}
	if err := localPaths(rest[1:]); err != nil {
		return nil, err
	}
	out := append([]string{"--no-config"}, opts...)
	out = append(out, "--regexp="+rest[0], "--")
	return append(out, rest[1:]...), nil
}

// vetAwk returns args when the program is approved and each path is local.
func vetAwk(args []string) ([]string, error) {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return nil, errors.New("awk gets an option or no program")
	}
	if _, ok := approvedAwk[args[0]]; !ok {
		return nil, fmt.Errorf("the awk program %q is not in approvedAwk: review it, then add it with its reason", args[0])
	}
	return args, localPaths(args[1:])
}

// shellWords splits command into tokens as bash would, with $P as
// providers/demo. Only an unquoted | marks a pipe token; a quoted | stays a
// literal word. It refuses each other shell operator outside quotes, such as
// ; & < > ( ) or a glob, and any variable other than $P.
func shellWords(command string) ([]shellToken, error) {
	var tokens []shellToken
	var word strings.Builder
	inWord := false
	var quote byte // ' or " inside quotes, else 0
	flush := func() {
		if inWord {
			tokens = append(tokens, shellToken{text: word.String()})
			word.Reset()
			inWord = false
		}
	}
	for i := 0; i < len(command); i++ {
		c := command[i]
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
			} else {
				word.WriteByte(c)
			}
		case quote == '"' && c == '"':
			quote = 0
		case quote == '"' && c == '\\' && i+1 < len(command) && strings.IndexByte("\"\\$`", command[i+1]) >= 0:
			i++
			word.WriteByte(command[i])
		case c == '$':
			if !strings.HasPrefix(command[i:], "$P") || i+2 < len(command) && isNameByte(command[i+2]) {
				return nil, errors.New("it expands a variable other than $P")
			}
			word.WriteString("providers/demo")
			inWord = true
			i++
		case c == '`':
			return nil, errors.New("it substitutes a command")
		case quote == '"':
			word.WriteByte(c)
		case c == ' ' || c == '\t':
			flush()
		case c == '\'' || c == '"':
			quote, inWord = c, true
		case c == '|':
			flush()
			tokens = append(tokens, shellToken{text: "|", pipe: true})
		case strings.IndexByte(";&<>()\\*?[]{}~#!\n\r", c) >= 0:
			return nil, fmt.Errorf("it holds %q outside quotes", c)
		default:
			word.WriteByte(c)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, errors.New("it leaves a quote open")
	}
	flush()
	if len(tokens) == 0 {
		return nil, errors.New("it holds no command")
	}
	return tokens, nil
}

func isNameByte(c byte) bool {
	return c == '_' || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// localPaths refuses a path that is absolute, leaves the planted checkout,
// or reads as an option.
func localPaths(paths []string) error {
	for _, p := range paths {
		if !filepath.IsLocal(p) || strings.HasPrefix(p, "-") {
			return fmt.Errorf("the path %q is not in the planted checkout", p)
		}
	}
	return nil
}

// run runs s from root with no environment, for at most ten seconds, and
// returns what it prints. rg and awk exit 1 when they find nothing.
func (s search) run(root string) (string, error) {
	path, err := exec.LookPath(s.program)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, s.args...)
	cmd.Dir, cmd.Env = root, []string{}
	out, err := cmd.CombinedOutput()
	if exit := (*exec.ExitError)(nil); err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
		return "", fmt.Errorf("%w: %s", err, out)
	}
	if !s.unique {
		return string(out), nil
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	slices.Sort(lines)
	return strings.Join(slices.Compact(lines), "\n") + "\n", nil
}
