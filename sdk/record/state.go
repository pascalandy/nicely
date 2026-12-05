package record

import (
	"os"

	"github.com/pascalandy/nicely/sdk/config"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
)

// Runs returns the runs folder of the state folder that HOME and the
// environment give, as Configuration in contract.md defines. Without an
// absolute state folder it returns CONFIG_INVALID, so a caller refuses
// before any effect instead of keeping records in the current folder.
func Runs(p *i18n.Printer) (Store, *contract.Problem) {
	home, _ := os.UserHomeDir()
	state := config.Locate(home, os.LookupEnv).State
	if state == "" {
		return Store{}, &contract.Problem{Code: contract.ConfigInvalid, Message: p.T("record.no_state"), Hint: p.T("record.no_state_hint")}
	}
	return Store{Dir: Folder(state)}, nil
}
