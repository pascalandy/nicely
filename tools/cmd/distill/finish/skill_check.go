package finish

import (
	"fmt"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/markdown"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

// Read only visible examples. A group lists commands but cannot describe their individual contracts.
func checkSkill(body string, m contract.Manifest) []records.Diagnostic {
	var ds []records.Diagnostic
	for line := range markdown.Lines(markdown.Parse(body)) {
		text := line.Content()
		var groups []string
		describesCommand := false
		issue := func(field, path, msg string) {
			ds = append(ds, records.Diagnostic{File: "skill/SKILL.md", Field: field, Job: path, Message: fmt.Sprintf("line %d: %s", line.Number, msg)})
		}
		for start, end := range markdown.CodeSpans(text) {
			words := strings.Fields(strings.Trim(text[start:end], "`"))
			if len(words) < 2 || words[0] != "ncly" {
				continue
			}
			describe := words[1] == "describe"
			args := words[1:]
			if describe {
				args = args[1:]
			}
			if len(args) == 0 || args[0] != m.Domain {
				continue
			}
			placeholder := false
			path := args[:1]
			cmd, ok := m.Command(args[0])
			for _, word := range args[1:] {
				placeholder = strings.HasPrefix(word, "<") || strings.HasPrefix(word, "[")
				if placeholder || strings.HasPrefix(word, "-") {
					break
				}
				next, found := m.Command(strings.Join(args[:len(path)+1], " "))
				if !found && ok && m.Runs(cmd) && !describe {
					break
				}
				path = args[:len(path)+1]
				cmd, ok = next, found
				if !ok {
					break
				}
			}
			if !ok {
				issue("skill_unknown_command", strings.Join(path, " "), "unknown command or group")
				continue
			}
			if !describe || !slices.Contains(args, "--json") {
				continue
			}
			if placeholder || m.Runs(cmd) {
				describesCommand = true
			} else {
				groups = append(groups, strings.Join(path, " "))
			}
		}
		// A line can list a group and direct readers to a command for its contract.
		if len(groups) > 0 && !describesCommand && promisesContract(text) {
			for _, group := range groups {
				issue("skill_false_discovery", group, "describe a runnable command for schemas, flags or error codes")
			}
		}
	}
	return ds
}

func promisesContract(text string) bool {
	prose := strings.ToLower(markdown.WithoutCode(text))
	for _, word := range []string{"schema", "flag", "error code"} {
		if strings.Contains(prose, word) {
			return true
		}
	}
	return false
}
