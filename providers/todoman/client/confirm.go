package client

import (
	"os"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/tui"
)

func (s *session) confirm(c change) (bool, error) {
	call := s.call
	if call.Flags["force"] == "true" {
		return true, nil
	}
	if call.Mode != contract.Interactive {
		return false, nil
	}
	p := call.Printer
	return tui.Confirm(s.ctx, call.Stdin, call.Stdout, os.Getenv("NO_COLOR") != "", tui.Confirmation{
		Question: p.T("todoman.ask-"+c.op, map[string]any{"Task": provider.Display(c.key)}),
		Choices:  p.T("confirm.choices", nil),
		Yes:      p.T("confirm.yes", nil),
	})
}
