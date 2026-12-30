package mise

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func linkedSetup(command string) func(*testing.T, string) provider.Call {
	return func(t *testing.T, dir string) provider.Call {
		return guardCall(t, command, dir+"/exported")
	}
}

func TestLinkedGuard(t *testing.T) {
	providertest.LinkedOutput(t, Provider, "mise format", "exported", linkedSetup("mise format"))
	providertest.LinkedOutput(t, Provider, "mise check", "exported", linkedSetup("mise check"))
	providertest.LinkedOutput(t, Provider, "mise tasks list", "exported", linkedSetup("mise tasks list"))
	providertest.LinkedOutput(t, Provider, "mise tasks info", "exported", linkedSetup("mise tasks info"))
	providertest.LinkedOutput(t, Provider, "mise tasks deps", "exported", linkedSetup("mise tasks deps"))
	providertest.LinkedOutput(t, Provider, "mise tasks plan", "exported", linkedSetup("mise tasks plan"))
	providertest.LinkedOutput(t, Provider, "mise tasks validate", "exported", linkedSetup("mise tasks validate"))
	providertest.LinkedOutput(t, Provider, "mise tasks docs", "exported", linkedSetup("mise tasks docs"))
	providertest.LinkedOutput(t, Provider, "mise run", "exported", linkedSetup("mise run"))
	providertest.LinkedOutput(t, Provider, "mise list", "exported", linkedSetup("mise list"))
	providertest.LinkedOutput(t, Provider, "mise where", "exported", linkedSetup("mise where"))
	providertest.LinkedOutput(t, Provider, "mise exec", "exported", linkedSetup("mise exec"))
}
