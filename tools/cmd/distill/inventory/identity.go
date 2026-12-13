package inventory

import (
	"fmt"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

type Identity struct {
	Executable, PublicName string
	Aliases                []string
}

func validProviderName(name string) bool {
	parts := strings.Split(name, "-")
	return len(parts) <= 2 && !slices.ContainsFunc(parts, func(part string) bool { return !records.IsID(part) })
}

func Resolve(request string, catalog []Identity) (Identity, []records.Diagnostic) {
	var matches []Identity
	var candidates []string
	seen := map[string]bool{}
	for _, identity := range catalog {
		names := append([]string{identity.Executable, identity.PublicName}, identity.Aliases...)
		if slices.ContainsFunc(names, func(name string) bool { return strings.EqualFold(strings.TrimSpace(request), name) }) {
			key := identity.PublicName + "\x00" + identity.Executable
			if !seen[key] {
				matches, seen[key] = append(matches, identity), true
				candidates = append(candidates, fmt.Sprintf("%s (%s)", identity.PublicName, identity.Executable))
			}
		}
	}
	if len(matches) == 1 {
		if !validProviderName(matches[0].PublicName) {
			return Identity{}, []records.Diagnostic{{Field: "tool.public_name", Message: "invalid public provider name: " + matches[0].PublicName}}
		}
		return matches[0], nil
	}
	if len(matches) == 0 {
		return Identity{}, []records.Diagnostic{{Field: "tool.requested", Message: fmt.Sprintf("unknown tool alias %q", request)}}
	}
	slices.Sort(candidates)
	return Identity{}, []records.Diagnostic{{Field: "tool.requested", Message: fmt.Sprintf("tool alias %q resolves to %d identities; candidates: %s", request, len(matches), strings.Join(candidates, ", "))}}
}
