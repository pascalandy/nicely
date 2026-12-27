package finish

import (
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

var (
	codeSpan   = regexp.MustCompile("`+[^`\n]*`+")
	guideLink  = regexp.MustCompile(`\[[^\]\n]+\]\(([^)\n]+)\)`)
	domainPage = regexp.MustCompile(`^references/[a-z][a-z0-9-]*\.md$`)
	taskRow    = regexp.MustCompile("^\\| `([a-z][a-z0-9-]*)` \\| ([^|]+) \\|$")
)

// Read only the pages an agent can reach from the installed guide.
func readCatalog(repo string) (map[string]string, string, error) {
	data, err := os.ReadFile(filepath.Join(repo, GuideFile))
	header, ok := strings.CutPrefix(string(data), "---\n")
	header, body, end := strings.Cut(header, "\n---\n")
	var skill struct{ Name, Description string }
	if err != nil || !ok || !end || yaml.Unmarshal([]byte(header), &skill) != nil || skill.Name != "use-nicely" ||
		len(strings.Fields(skill.Description)) < 3 || utf8.RuneCountInString(skill.Description) > 1024 {
		return nil, GuideFile, fmt.Errorf("restore use-nicely skill metadata")
	}
	dir := path.Dir(GuideFile)
	pages := map[string]bool{}
	for _, link := range guideLink.FindAllStringSubmatch(guideProse(body), -1) {
		target := link[1]
		if strings.HasPrefix(target, "https://") {
			continue
		}
		if !domainPage.MatchString(target) || pages[target] {
			return nil, GuideFile, fmt.Errorf("link each local domain page once: %s", target)
		}
		pages[target] = true
	}
	refs := path.Join(dir, "references")
	entries, err := os.ReadDir(filepath.Join(repo, refs))
	if err != nil || len(pages) == 0 {
		return nil, GuideFile, fmt.Errorf("link the use-nicely domain pages")
	}
	providers := map[string]string{}
	for _, entry := range entries {
		target := "references/" + entry.Name()
		file := path.Join(dir, target)
		if !pages[target] {
			return nil, GuideFile, fmt.Errorf("link %s from the guide", target)
		}
		delete(pages, target)
		if !entry.Type().IsRegular() {
			return nil, file, fmt.Errorf("use a regular file for %s", target)
		}
		data, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(file)))
		if err != nil {
			return nil, file, err
		}
		if err := readTasks(string(data), file, providers); err != nil {
			return nil, file, err
		}
	}
	if len(pages) > 0 {
		missing := slices.Sorted(maps.Keys(pages))[0]
		return nil, GuideFile, fmt.Errorf("restore the missing page %s", missing)
	}
	return providers, "", nil
}

func readTasks(page, file string, providers map[string]string) error {
	_, rows, ok := strings.Cut(page, "| Provider | Tasks |\n|---|---|\n")
	if !ok || strings.TrimSpace(rows) == "" {
		return fmt.Errorf("restore the provider task table in %s", file)
	}
	for _, row := range strings.Split(strings.TrimSpace(rows), "\n") {
		fields := taskRow.FindStringSubmatch(row)
		if fields == nil || len(strings.Fields(fields[2])) < 2 {
			return fmt.Errorf("give each provider a slug and tasks in %s: %q", file, row)
		}
		slug := fields[1]
		if first := providers[slug]; first != "" {
			return fmt.Errorf("duplicate provider %s in %s and %s", slug, first, file)
		}
		providers[slug] = file
	}
	return nil
}

// Ignore link examples in Markdown code spans and fenced blocks.
func guideProse(body string) string {
	var prose strings.Builder
	var fence string
	for line := range strings.Lines(body) {
		text := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(text, fence) && strings.Trim(text, fence[:1]) == "" {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(text, "```") || strings.HasPrefix(text, "~~~") {
			fence = text[:len(text)-len(strings.TrimLeft(text, text[:1]))]
			continue
		}
		prose.WriteString(codeSpan.ReplaceAllString(line, ""))
	}
	return prose.String()
}
