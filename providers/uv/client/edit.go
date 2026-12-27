package client

import (
	"bytes"
	"os"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pelletier/go-toml/v2"
)

var (
	pin         = regexp.MustCompile("^3[.][0-9]{1,2}$")
	requirement = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*(\[[A-Za-z0-9_.,-]+\])?([ ]*(===|==|!=|~=|>=|<=|>|<)[ ]*[A-Za-z0-9.*+!_-]+(,[ ]*)?)*(;[ A-Za-z0-9_"'.<>=!()-]+)?$`)
)

func inline(b []byte) ([]string, []byte, bool) {
	_, body, found := bytes.Cut(b, []byte("# /// script\n"))
	header, rest, end := bytes.Cut(body, []byte("# ///\n"))
	if !found || !end {
		return nil, nil, false
	}
	var lines []string
	for _, line := range strings.Split(strings.TrimSuffix(string(header), "\n"), "\n") {
		if !strings.HasPrefix(line, "# ") {
			return nil, nil, false
		}
		lines = append(lines, line[2:])
	}
	var meta struct {
		Dependencies []string
		Tool         map[string]any
	}
	if toml.Unmarshal([]byte(strings.Join(lines, "\n")), &meta) != nil || meta.Dependencies == nil || len(meta.Tool) > 0 {
		return nil, nil, false
	}
	return meta.Dependencies, rest, true
}

func (p *Plan) prepareInline(c provider.Call, path string) bool {
	if len(c.Args) < 2 || platform.CheckRegularInput(c.Args[0]) != nil || platform.CheckDistinctPaths(c.Args[0], path) != nil {
		return false
	}
	b, err := os.ReadFile(c.Args[0])
	_, _, ok := inline(b)
	if err != nil || !ok {
		return false
	}
	p.source = b
	p.input = "script.py"
	if c.Path == "uv inline lock" {
		return true
	}
	return len(c.Args) == 3 && p.setEdit(c.Path, c.Args[1])
}

func (p *Plan) setEdit(cmd, value string) bool {
	p.value = value
	if strings.HasSuffix(cmd, " add") {
		return requirement.MatchString(value)
	}
	return packageName.MatchString(value)
}

func (p Plan) editArgs(cmd string) []string {
	words := strings.Fields(cmd)
	args := []string{words[len(words)-1], "--frozen", "--python", "3"}
	if p.input == "script.py" {
		args = append(args, "--script", p.input)
	}
	if strings.HasSuffix(cmd, " add") {
		args = append(args, "--no-build", "--no-index")
	}
	return append(args, p.value)
}

func (p Plan) edited(cmd string, b []byte) bool {
	if bytes.Equal(b, p.source) {
		return false
	}
	var deps []string
	if p.input == "script.py" {
		_, body, _ := inline(p.source)
		after, tail, ok := inline(b)
		if !ok || !bytes.Equal(body, tail) {
			return false
		}
		deps = after
	} else {
		var cfg project
		if toml.Unmarshal(b, &cfg) != nil || cfg.Project.Name != p.name || cfg.Project.Version != p.version {
			return false
		}
		deps = cfg.Project.Dependencies
	}
	add := strings.HasSuffix(cmd, " add")
	for _, d := range deps {
		if add && normalRequirement(d) == normalRequirement(p.value) {
			return true
		}
		if !add && normalize(depName.FindString(d)) == normalize(p.value) {
			return false
		}
	}
	return !add
}

var depName = regexp.MustCompile("^[a-zA-Z0-9_.-]+")

var separators = regexp.MustCompile("[-_.]+")

func normalize(s string) string { return separators.ReplaceAllString(strings.ToLower(s), "-") }
func normalRequirement(s string) string {
	n := depName.FindString(s)
	return normalize(n) + strings.ReplaceAll(s[len(n):], " ", "")
}

// Validate identity before asking uv to verify freshness.
func standalone() bool {
	if platform.CheckRegularInput("pyproject.toml") != nil || platform.CheckRegularInput("uv.lock") != nil {
		return false
	}
	b, e := os.ReadFile("pyproject.toml")
	l, err := os.ReadFile("uv.lock")
	var cfg project
	var lock struct {
		Version int
		Package []struct {
			Name, Version string
			Source        struct{ Virtual string }
		}
	}
	if e != nil || err != nil || toml.Unmarshal(b, &cfg) != nil || toml.Unmarshal(l, &lock) != nil || lock.Version != 1 || len(lock.Package) == 0 {
		return false
	}
	for _, pkg := range lock.Package {
		if pkg.Source.Virtual == "." && normalize(pkg.Name) == normalize(cfg.Project.Name) && pkg.Version == cfg.Project.Version && pkg.Name != "" && pkg.Version != "" {
			return true
		}
	}
	return false
}
