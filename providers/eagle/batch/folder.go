// Package batch implements folder resolution, item classification, and
// resilient sequential image description runs for Eagle 4.
package batch

import (
	"fmt"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/providers/eagle/client"
	"github.com/pascalandy/nicely/sdk/provider"
)

// FolderSummary describes one Eagle folder with its full slash path and descendants.
type FolderSummary struct {
	ID                   string   `json:"id"`
	Name                 string   `json:"name"`
	Path                 string   `json:"path"`
	ParentID             string   `json:"parent_id"`
	ImageCount           int      `json:"image_count"`
	DescendantImageCount int      `json:"descendant_image_count"`
	AmbiguousName        bool     `json:"ambiguous_name"`
	DescendantIDs        []string `json:"-"`
}

// FolderNotFoundError reports that no Eagle folder matched the query.
type FolderNotFoundError struct{ Query string }

func (e *FolderNotFoundError) Error() string { return fmt.Sprintf("folder %q not found", e.Query) }

// AmbiguousFolderError reports that a folder query matched multiple folders.
type AmbiguousFolderError struct {
	Query   string
	Matches []FolderSummary
}

func (e *AmbiguousFolderError) Error() string {
	return fmt.Sprintf("folder %q matched %d folders", e.Query, len(e.Matches))
}

// FormatMatches renders every conflicting folder with terminal-safe escaping.
func (e *AmbiguousFolderError) FormatMatches() string {
	parts := make([]string, 0, len(e.Matches))
	for _, m := range e.Matches {
		parts = append(parts, fmt.Sprintf("%s (id=%s)", provider.Display(m.Path), provider.Display(m.ID)))
	}
	return strings.Join(parts, ", ")
}

// FlattenFolders walks Eagle's nested folder tree into flat summaries with paths.
func FlattenFolders(roots []client.EagleFolder) []FolderSummary {
	var out []FolderSummary
	var walk func(nodes []client.EagleFolder, parentID, parentPath string) []string
	walk = func(nodes []client.EagleFolder, parentID, parentPath string) []string {
		var collected []string
		for _, node := range nodes {
			path := node.Name
			if parentPath != "" {
				path = parentPath + "/" + node.Name
			}
			idx := len(out)
			out = append(out, FolderSummary{
				ID:                   node.ID,
				Name:                 node.Name,
				Path:                 path,
				ParentID:             parentID,
				ImageCount:           node.ImageCount,
				DescendantImageCount: node.DescendantImageCount,
			})
			descendants := walk(node.Children, node.ID, path)
			out[idx].DescendantIDs = descendants
			if out[idx].DescendantImageCount == 0 && out[idx].ImageCount > 0 {
				out[idx].DescendantImageCount = out[idx].ImageCount
			}
			collected = append(collected, node.ID)
			collected = append(collected, descendants...)
		}
		return collected
	}
	walk(roots, "", "")

	nameCounts := make(map[string]int, len(out))
	for _, f := range out {
		nameCounts[f.Name]++
	}
	for i := range out {
		out[i].AmbiguousName = nameCounts[out[i].Name] > 1
	}
	return out
}

// ResolveFolder resolves a folder query by ID, full slash path, or unique name.
func ResolveFolder(folders []FolderSummary, query string) (FolderSummary, error) {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return FolderSummary{}, &FolderNotFoundError{Query: query}
	}
	for _, f := range folders {
		if f.ID == trimmed {
			return f, nil
		}
	}
	var pathMatches []FolderSummary
	for _, f := range folders {
		if f.Path == trimmed {
			pathMatches = append(pathMatches, f)
		}
	}
	if len(pathMatches) == 1 {
		return pathMatches[0], nil
	}
	if len(pathMatches) > 1 {
		return FolderSummary{}, &AmbiguousFolderError{Query: trimmed, Matches: pathMatches}
	}

	var nameMatches []FolderSummary
	for _, f := range folders {
		if f.Name == trimmed {
			nameMatches = append(nameMatches, f)
		}
	}
	if len(nameMatches) == 1 {
		return nameMatches[0], nil
	}
	if len(nameMatches) > 1 {
		return FolderSummary{}, &AmbiguousFolderError{Query: trimmed, Matches: nameMatches}
	}
	return FolderSummary{}, &FolderNotFoundError{Query: trimmed}
}

// TargetFolderIDs returns the root folder ID alone, or with every descendant ID.
func TargetFolderIDs(folder FolderSummary, includeSubfolders bool) []string {
	if !includeSubfolders || len(folder.DescendantIDs) == 0 {
		return []string{folder.ID}
	}
	ids := make([]string, 0, 1+len(folder.DescendantIDs))
	ids = append(ids, folder.ID)
	for _, id := range folder.DescendantIDs {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}
