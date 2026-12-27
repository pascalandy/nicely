package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// gapProblems keeps the list of commands without a disturbance case from growing.
// A command may join it only when the base already had the command without a case.
// That happens when a better check finds an old gap.
func gapProblems(root, base string, changes []change) ([]string, error) {
	old, now := map[string]bool{}, map[string]bool{}
	for _, c := range changes {
		if ok, _ := path.Match("tools/cmd/plan/file_gaps_*_test.go", c.path); !ok {
			continue
		}
		for _, side := range []struct {
			src  []byte
			gaps map[string]bool
		}{{c.old, old}, {c.new, now}} {
			if side.src == nil {
				continue
			}
			if err := readGaps(c.path, side.src, side.gaps); err != nil {
				return nil, err
			}
		}
	}
	added := map[string][]string{}
	for command := range now {
		if !old[command] {
			provider, _, _ := strings.Cut(command, " ")
			added[provider] = append(added[provider], command)
		}
	}
	var problems []string
	for provider, commands := range added {
		folder := path.Join("providers", provider)
		listed, err := limitsGit(root, "ls-tree", "--name-only", base, "--", folder+"/")
		if err != nil {
			return nil, err
		}
		names := strings.Fields(string(listed))
		// A file that the base lacks reads as empty. Any other failure stops the check.
		atBase := func(name string) ([]byte, error) {
			if !slices.Contains(names, folder+"/"+name) {
				return nil, nil
			}
			return limitsGit(root, "show", base+":./"+folder+"/"+name)
		}
		data, err := atBase("manifest.toml")
		if err != nil {
			return nil, err
		}
		var manifest struct{ Commands []struct{ Path string } }
		if err := toml.Unmarshal(data, &manifest); err != nil {
			return nil, fmt.Errorf("manifest of %s at %s: %w", provider, base, err)
		}
		known := map[string]bool{}
		for _, c := range manifest.Commands {
			known[c.Path] = true
		}
		guards := map[string][]string{}
		for kind := range guardHelpers {
			src, err := atBase(kind + "_guard_test.go")
			if err != nil {
				return nil, err
			}
			if src == nil {
				continue
			}
			if guards[kind], err = guardCommands(kind, src); err != nil {
				return nil, fmt.Errorf("%s guard of %s at %s: %w", kind, provider, base, err)
			}
		}
		for _, command := range commands {
			quoted := strconv.Quote(command)
			if !known[command] {
				problems = append(problems, fmt.Sprintf("%s is a new command. Give it a case of sdk/providertest, not a line in the list of file gaps", quoted))
				continue
			}
			for kind, tested := range guards {
				if slices.Contains(tested, command) {
					problems = append(problems, fmt.Sprintf("%s had a %s case. Keep that case, and leave the command out of the list of file gaps", quoted, kind))
				}
			}
		}
	}
	slices.Sort(problems)
	return problems, nil
}

// readGaps adds each "provider verb" of a gap file to gaps.
func readGaps(name string, src []byte, gaps map[string]bool) error {
	file, err := parser.ParseFile(token.NewFileSet(), name, src, 0)
	if err != nil {
		return err
	}
	ast.Inspect(file, func(n ast.Node) bool {
		pair, ok := n.(*ast.KeyValueExpr)
		if !ok {
			return true
		}
		key, keyOK := pair.Key.(*ast.BasicLit)
		value, valueOK := pair.Value.(*ast.BasicLit)
		if !keyOK || !valueOK {
			err = fmt.Errorf("%s: write each file gap as two plain strings", name)
			return false
		}
		provider, keyErr := strconv.Unquote(key.Value)
		verbs, valueErr := strconv.Unquote(value.Value)
		if keyErr != nil || valueErr != nil {
			err = fmt.Errorf("%s: write each file gap as two plain strings", name)
			return false
		}
		for verb := range strings.SplitSeq(verbs, ", ") {
			gaps[provider+" "+verb] = true
		}
		return true
	})
	return err
}
