package client

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
	"github.com/pelletier/go-toml/v2"
)

type task struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Depends     []string `json:"depends"`
}

func (p Plan) decode(c provider.Call, e wrap.Ended) (string, int, bool) {
	b := e.Stdout
	s := string(b)
	a := c.Args
	switch c.Path {
	case "mise version":
		var v struct{ Version string }
		returnVersion := json.Unmarshal(b, &v) == nil && len(strings.Fields(v.Version)) > 0 && release.MatchString(strings.Fields(v.Version)[0])
		return v.Version, 1, returnVersion
	case "mise manual":
		return s, 1, strings.Contains(s, "Usage: mise ")
	case "mise backends":
		names := strings.Fields(s)
		for _, v := range names {
			if !name.MatchString(v) {
				return "", 0, false
			}
		}
		return s, len(names), len(names) > 0
	case "mise registry":
		var rows []struct{ Short string }
		if json.Unmarshal(b, &rows) != nil || len(rows) == 0 {
			return "", 0, false
		}
		names := make([]string, len(rows))
		for i, r := range rows {
			if r.Short == "" {
				return "", 0, false
			}
			names[i] = r.Short
		}
		return strings.Join(names, "\n"), len(rows), true
	case "mise format":
		data, err := os.ReadFile(filepath.Join(p.project, "mise.toml"))
		var parsed map[string]any
		return string(data), 1, err == nil && len(data) > 0 && toml.Unmarshal(data, &parsed) == nil
	case "mise check":
		return strconv.FormatBool(e.Exit == 0), 1, true
	case "mise tasks info":
		var t task
		if json.Unmarshal(b, &t) != nil || t.Name != a[1] {
			return "", 0, false
		}
		out, _ := json.Marshal(t)
		return string(out), 1, true
	case "mise tasks list":
		var tasks []task
		if json.Unmarshal(b, &tasks) != nil || tasks == nil {
			return "", 0, false
		}
		names := make([]string, len(tasks))
		for i, t := range tasks {
			if t.Name == "" {
				return "", 0, false
			}
			names[i] = t.Name
		}
		out, _ := json.Marshal(names)
		return string(out), len(names), true
	case "mise tasks validate":
		var report map[string]json.RawMessage
		if json.Unmarshal(b, &report) != nil {
			return "", 0, false
		}
		counts := map[string]int{}
		for _, key := range []string{"tasks_validated", "errors", "warnings"} {
			var n *int
			if json.Unmarshal(report[key], &n) != nil || n == nil || *n < 0 {
				return "", 0, false
			}
			counts[key] = *n
		}
		if (e.Exit == 1) != (counts["errors"] > 0) {
			return "", 0, false
		}
		out, _ := json.Marshal(counts)
		return string(out), counts["tasks_validated"], true
	case "mise list":
		var tools map[string][]struct {
			Version   string
			Installed bool
		}
		if json.Unmarshal(b, &tools) != nil {
			return "", 0, false
		}
		rows := tools[a[0]]
		return a[0] + "@local", 1, len(rows) == 1 && rows[0].Installed && rows[0].Version == "local"
	case "mise where":
		path, err := filepath.EvalSymlinks(strings.TrimSpace(s))
		expected, _ := filepath.EvalSymlinks(filepath.Join(p.root, "local"))
		return a[1], 1, err == nil && path == expected
	case "mise tasks docs":
		return s, 1, strings.Contains(s, "## ")
	case "mise tasks plan", "mise tasks deps":
		return strings.ReplaceAll(s, p.project, "."), 1, strings.Contains(s, a[1])
	default:
		return s, 1, len(b) > 0 && utf8.Valid(b) && !strings.ContainsRune(s, 0)
	}
}
