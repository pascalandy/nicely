package client

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type book map[string]string

// Khard uses UID as a filename on move. Accept only a single plain identifier.
var safeUID = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.:@+-]*$`)

func properties(data string) []string {
	s := strings.ReplaceAll(data, "\r\n", "\n")
	s = strings.NewReplacer("\n ", "", "\n\t", "").Replace(s)
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	slices.Sort(lines)
	return lines
}

func identifier(data string) string {
	uid := ""
	for _, line := range properties(data) {
		key, value, _ := strings.Cut(line, ":")
		field, _, _ := strings.Cut(key, ";")
		if strings.EqualFold(field, "uid") || strings.HasSuffix(strings.ToUpper(field), ".UID") {
			if uid != "" || !strings.EqualFold(key, "uid") || !safeUID.MatchString(value) {
				return ""
			}
			uid = value
		}
	}
	return uid
}

func vcardUID(data string) string {
	uid := ""
	for _, line := range properties(data) {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		field, _, _ := strings.Cut(key, ";")
		if strings.EqualFold(field, "uid") || strings.HasSuffix(strings.ToUpper(field), ".UID") {
			value = strings.TrimSpace(value)
			if uid != "" || value == "" {
				return ""
			}
			uid = value
		}
	}
	return uid
}

func readBook(dir string, seen map[string]bool) (book, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	b := book{}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || platform.CheckRegularInput(dir+"/"+name) != nil || !strings.HasSuffix(name, ".vcf") || strings.ContainsAny(name, "\n\r") {
			return nil, fs.ErrInvalid
		}
		data, err := os.ReadFile(dir + "/" + name)
		if err != nil || !card(data) {
			return nil, fs.ErrInvalid
		}
		id := identifier(string(data))
		if id == "" || seen[id] {
			return nil, fs.ErrInvalid
		}
		seen[id] = true
		b[name] = string(data)
	}
	return b, nil
}

func (b book) write(dir string) error {
	if err := os.Mkdir(dir, 0o700); err != nil {
		return err
	}
	for name, data := range b {
		if err := os.WriteFile(dir+"/"+name, []byte(data), 0o600); err != nil {
			return err
		}
	}
	return nil
}

// Resolve aliases with OS symlink semantics before checking ancestry or publishing.
func canonicalDir(path string) string {
	if path == "" || path == "-" {
		return ""
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ""
	}
	abs, err := filepath.Abs(resolved)
	if err != nil {
		return ""
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return ""
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return ""
	}
	return abs
}

func trimBookEntry(path string) string {
	for path != "/" {
		trimmed := strings.TrimRight(path, "/")
		if trimmed == "" {
			return "/"
		}
		if before, ok := strings.CutSuffix(trimmed, "/."); ok {
			path = before
			if path == "" {
				return "/"
			}
			continue
		}
		return trimmed
	}
	return path
}

func bookDir(path string) string {
	if path == "" || path == "-" {
		return ""
	}
	// Strip only trailing slashes and /. so Lstat inspects the book entry without collapsing "..".
	trimmed := trimBookEntry(path)
	info, err := os.Lstat(trimmed)
	if err != nil || !info.IsDir() {
		return ""
	}
	return canonicalDir(trimmed)
}

func inside(path, root string) bool {
	for {
		if platform.CheckDistinctPaths(path, root) != nil {
			return true
		}
		parent := filepath.Dir(path)
		if parent == path {
			return false
		}
		path = parent
	}
}

func books(ctx context.Context, c provider.Call, p wrap.Program, op string) (Result, *contract.Outcome) {
	var r Result
	args := c.Args
	output, query := args[len(args)-1], args[len(args)-2]
	parent, name := filepath.Split(output)
	if parent == "" {
		parent = "."
	}
	parent = canonicalDir(parent)
	if parent == "" || name == "" || name == "." || name == ".." || output == "-" || strings.TrimSpace(query) == "" {
		return r, invalid(c)
	}
	dest := filepath.Join(parent, name)
	src := bookDir(args[0])
	if src == "" || inside(dest, src) {
		return r, invalid(c)
	}
	seen := map[string]bool{}
	a, err := readBook(src, seen)
	if err != nil {
		return r, invalid(c)
	}
	b := book{}
	var dst string
	if op == "move" {
		dst = bookDir(args[1])
		if dst == "" || inside(dest, dst) || inside(src, dst) || inside(dst, src) {
			return r, invalid(c)
		}
		b, err = readBook(dst, seen)
		if err != nil {
			return r, invalid(c)
		}
	}
	if _, err := os.Lstat(dest); err == nil {
		return r, outputExists(c)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return r, invalid(c)
	}
	if c.Flags["force"] != "true" {
		o := provider.Fail(c, contract.ConfirmationRequired, "khard.confirm", "khard.confirm_hint", nil)
		return r, &o
	}
	// Keep scratch files outside both books and use the resolved path in
	// khard's line-based configuration and filename response.
	tmp := canonicalDir(os.TempDir())
	if tmp == "" || strings.ContainsAny(tmp, "\r\n#,%$") || inside(tmp, src) || (dst != "" && inside(tmp, dst)) {
		return r, invalid(c)
	}
	dir, err := os.MkdirTemp(tmp, "khard-")
	if err != nil {
		return r, failure(c)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	source, target := dir+"/source", dir+"/target"
	if a.write(source) != nil || b.write(target) != nil || config(dir, source, target) != nil {
		return r, failure(c)
	}
	p.Args = []string{"-c", dir + "/config", "filename", "-a", "Local", "--", query}
	end, problem := wrap.Exec(ctx, c, p)
	if problem != nil {
		return r, problem
	}
	if end.Exit == 1 && len(end.Stderr) == 0 {
		return r, invalid(c)
	}
	if end.Exit != 0 {
		return r, failed(c, end)
	}
	file := filepath.Base(strings.TrimSuffix(string(end.Stdout), "\n"))
	data, ok := a[file]
	if !ok || string(end.Stdout) != source+"/"+file+"\n" {
		return r, invalid(c)
	}
	moved := identifier(data) + ".vcf"
	if _, exists := b[moved]; op == "move" && exists {
		return r, invalid(c)
	}
	p.Args = []string{"-c", dir + "/config", op, "-a", "Local"}
	if op == "move" {
		p.Args = append(p.Args, "-A", "Target")
	} else {
		p.Args = append(p.Args, "--force")
	}
	p.Args = append(p.Args, "--", query)
	end, problem = wrap.Exec(ctx, c, p)
	if problem != nil {
		return r, problem
	}
	if end.Exit != 0 {
		return r, failed(c, end)
	}
	delete(a, file)
	after, err := readBook(source, map[string]bool{})
	if err != nil || !maps.Equal(a, after) {
		return r, failure(c)
	}
	got, err := readBook(target, map[string]bool{})
	if err != nil {
		return r, failure(c)
	}
	if op == "move" {
		// Khard reorders and folds properties when serializing a vCard.
		if !slices.Equal(properties(data), properties(got[moved])) {
			return r, failure(c)
		}
		b[moved] = got[moved]
	}
	if !maps.Equal(b, got) {
		return r, failure(c)
	}
	r.Output = output
	for _, cards := range []book{a, b} {
		for _, v := range cards {
			r.Bytes += int64(len(v))
		}
	}
	if c.Flags["dry-run"] == "true" {
		return r, nil
	}
	return r, publishBooks(c, parent, dest, op, a, b)
}

func publishBooks(c provider.Call, parent, dest, op string, a, b book) *contract.Outcome {
	stage, err := os.MkdirTemp(parent, ".khard-")
	if err != nil {
		return failure(c)
	}
	defer func() { _ = os.RemoveAll(stage) }()
	result := stage + "/result"
	if op == "move" {
		if os.Mkdir(result, 0o700) != nil || b.write(result+"/target") != nil {
			return failure(c)
		}
		result += "/source"
	}
	if a.write(result) != nil {
		return failure(c)
	}
	if err := move(stage+"/result", dest); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return outputExists(c)
		}
		return failure(c)
	}
	return nil
}
