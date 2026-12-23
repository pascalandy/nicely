package cli

import (
	"io"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/tui"
)

// writeServices prints the status report as aligned text.
// It shows the keychain line, an empty line, and each service with its source and grants.
// A service's problem follows its line under the source column.
func writeServices(w io.Writer, p *i18n.Printer, r statusReport) error {
	keychainLabel := p.T("auth.keychain_label")
	width := ansi.StringWidth(keychainLabel)
	for _, s := range r.Services {
		width = max(width, ansi.StringWidth(s.Service))
	}
	state := p.T("auth.state_available")
	if r.Keychain != "available" {
		state = p.T("auth.state_unavailable")
	}
	sources := map[string]string{
		sourceEnv:      p.T("auth.source_env"),
		sourceKeychain: p.T("auth.source_keychain"),
		sourceNone:     p.T("auth.source_none"),
	}
	sourceWidth := 0
	for _, s := range r.Services {
		sourceWidth = max(sourceWidth, ansi.StringWidth(sources[s.Source]))
	}
	indent := strings.Repeat(" ", width+2)
	var b strings.Builder
	b.WriteString(keychainLabel + strings.Repeat(" ", width-ansi.StringWidth(keychainLabel)+2) + state + "\n")
	if len(r.Services) > 0 {
		b.WriteString("\n")
	}
	for _, s := range r.Services {
		source := sources[s.Source]
		b.WriteString(tui.Bold(s.Service) + strings.Repeat(" ", width-ansi.StringWidth(s.Service)+2) + source)
		if len(s.Grants) > 0 {
			b.WriteString(strings.Repeat(" ", sourceWidth-ansi.StringWidth(source)+2) + grantsText(p, s.Grants))
		}
		b.WriteString("\n")
		if s.Code != "" {
			b.WriteString(indent + tui.ErrorLabel(p.T("auth.fail_label", map[string]any{"Code": s.Code})) + " " + s.Message + "\n")
			b.WriteString(indent + tui.HintLabel(p.T("error.hint")) + " " + s.Hint + "\n")
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// grantsText formats comma-separated grants as <slug>: granted or <slug>: not granted.
// An optional key adds , optional.
func grantsText(p *i18n.Printer, grants []grantEntry) string {
	texts := make([]string, 0, len(grants))
	for _, g := range grants {
		id := "auth.grant_not_granted"
		if g.Granted {
			id = "auth.grant_granted"
		}
		if g.Optional {
			id += "_optional"
		}
		texts = append(texts, p.T(id, map[string]any{"Domain": g.Domain}))
	}
	return strings.Join(texts, ", ")
}
