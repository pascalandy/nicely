package main

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// skippedDirs hold no links for checkDocs. skippedNames are fixture,
// dependency, and build folders. checkedHidden allows repository agent skills.
var (
	skippedDirs   = []string{"docs/archived"}
	skippedNames  = []string{"testdata", "node_modules", "dist"}
	checkedHidden = []string{".agents", "template/.agents"}
)

// scriptReadme is the one Markdown file inside a testdata folder that
// checkDocs validates.
const scriptReadme = "script/README.md"

// docLink holds a link target and the line where it appears.
type docLink struct {
	target string
	line   int
}

// checkDocs validates links, prose rules, and claims across Markdown files.
// Frozen milestone files and rolling-wave plans under plan/ receive link
// checks only, as D065 and D085 specify.
func checkDocs(root string, codes map[string]bool, c claims) ([]string, error) {
	var problems []string
	checkFile := func(rel string) {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", rel, err))
			return
		}
		for _, l := range links(string(data)) {
			if why := brokenLink(root, rel, l.target); why != "" {
				problems = append(problems, fmt.Sprintf("%s:%d: %s", rel, l.line, why))
			}
		}
		if (path.Dir(rel) == milestoneDir && path.Base(rel) != "README.md") || strings.HasPrefix(rel, "plan/") || strings.HasSuffix(rel, ".md.jinja") {
			return
		}
		problems = append(problems, checkProse(rel, string(data), codes)...)
		problems = append(problems, c.check(rel, string(data))...)
	}
	err := filepath.WalkDir(root, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			hidden := strings.HasPrefix(d.Name(), ".") && !slices.Contains(checkedHidden, rel)
			if rel != "." && (hidden || slices.Contains(skippedDirs, rel) || slices.Contains(skippedNames, d.Name())) {
				if readme := path.Join(rel, scriptReadme); d.Name() == "testdata" {
					if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(readme))); err == nil {
						checkFile(readme)
					}
				}
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(rel, ".md") || (strings.HasPrefix(rel, "template/") && strings.HasSuffix(rel, ".md.jinja")) {
			checkFile(rel)
		}
		return nil
	})
	return problems, err
}

// links returns the Markdown links of text outside code blocks and spans.
func links(text string) []docLink {
	var found []docLink
	var f fence
	for i, line := range strings.Split(text, "\n") {
		if f.in(line) {
			continue
		}
		for _, l := range mdLink.FindAllStringSubmatch(codeSpan.ReplaceAllString(line, ""), -1) {
			found = append(found, docLink{l[1], i + 1})
		}
	}
	return found
}

// brokenLink reports why target in file reaches no file or heading, or "".
func brokenLink(root, file, target string) string {
	if strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
		return ""
	}
	name, anchor, _ := strings.Cut(target, "#")
	full := filepath.Join(root, filepath.FromSlash(file))
	if name != "" {
		full = filepath.Join(root, filepath.FromSlash(path.Join(path.Dir(file), name)))
	}
	info, err := os.Stat(full)
	if err != nil && strings.HasPrefix(file, "template/") && name != "" {
		if jInfo, jErr := os.Stat(full + ".jinja"); jErr == nil {
			full, info, err = full+".jinja", jInfo, nil
		}
	}
	if err != nil {
		return fmt.Sprintf("the link %s points to a missing file", target)
	}
	if anchor == "" || info.IsDir() || !strings.HasSuffix(full, ".md") && !strings.HasSuffix(full, ".md.jinja") {
		return ""
	}
	if !slices.Contains(anchors(full), anchor) {
		return fmt.Sprintf("the link %s points to a missing heading", target)
	}
	return ""
}

var anchorCache = map[string][]string{}

// anchors returns the GitHub heading slugs of a Markdown file.
func anchors(file string) []string {
	if a, ok := anchorCache[file]; ok {
		return a
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var list []string
	seen := map[string]int{}
	var f fence
	for line := range strings.Lines(string(data)) {
		code := f.open != ""
		if !strings.HasPrefix(line, "    ") {
			code = f.in(line)
		}
		level := len(line) - len(strings.TrimLeft(line, "#"))
		if code || level == 0 || level > 6 || !strings.HasPrefix(line[level:], " ") {
			continue
		}
		s := slug(strings.TrimSpace(line[level:]))
		if n := seen[s]; n > 0 {
			list = append(list, s+"-"+strconv.Itoa(n))
		} else {
			list = append(list, s)
		}
		seen[s]++
	}
	anchorCache[file] = list
	return list
}

func slug(heading string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(heading) {
		switch {
		case unicode.IsLetter(r), unicode.IsNumber(r), unicode.IsMark(r), r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		}
	}
	return b.String()
}
