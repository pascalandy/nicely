package mise

import (
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestPrivateGuard(t *testing.T) {
	out := func() string { return filepath.Join(t.TempDir(), "exported") }

	p := out()
	providertest.PrivateOutput(t, Provider, "mise format", guardCall(t, "mise format", p), p)
	p = out()
	providertest.PrivateOutput(t, Provider, "mise check", guardCall(t, "mise check", p), p)
	p = out()
	providertest.PrivateOutput(t, Provider, "mise tasks list", guardCall(t, "mise tasks list", p), p)
	p = out()
	providertest.PrivateOutput(t, Provider, "mise tasks info", guardCall(t, "mise tasks info", p), p)
	p = out()
	providertest.PrivateOutput(t, Provider, "mise tasks deps", guardCall(t, "mise tasks deps", p), p)
	p = out()
	providertest.PrivateOutput(t, Provider, "mise tasks plan", guardCall(t, "mise tasks plan", p), p)
	p = out()
	providertest.PrivateOutput(t, Provider, "mise tasks validate", guardCall(t, "mise tasks validate", p), p)
	p = out()
	providertest.PrivateOutput(t, Provider, "mise tasks docs", guardCall(t, "mise tasks docs", p), p)
	p = out()
	providertest.PrivateOutput(t, Provider, "mise run", guardCall(t, "mise run", p), p)
	p = out()
	providertest.PrivateOutput(t, Provider, "mise list", guardCall(t, "mise list", p), p)
	p = out()
	providertest.PrivateOutput(t, Provider, "mise where", guardCall(t, "mise where", p), p)
	p = out()
	providertest.PrivateOutput(t, Provider, "mise exec", guardCall(t, "mise exec", p), p)
	p = out()
	providertest.PrivateOutput(t, Provider, "mise install-into", guardCall(t, "mise install-into", p), p)
}
