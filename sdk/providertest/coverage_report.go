package providertest

import (
	"flag"
	"os"
	"slices"
	"testing"

	"github.com/pascalandy/nicely/sdk/providerrepo"
)

// reportCoverage prints each deferral of a declared code, and fails t for
// each command, code, or obligation of ## Publication that no scenario
// observed. Run calls it after all
// scenarios finish. A run of one scenario, such as just scenario, skips it,
// because coverage needs every scenario (#422).
func (k *kit) reportCoverage(t *testing.T) {
	if name := os.Getenv(providerrepo.ScenarioEnv); name != "" {
		if run := flag.Lookup("test.run"); run != nil && run.Value.String() == providerrepo.ScenarioRun(name) {
			return
		}
	}
	notices := k.Reservations()
	if notice := k.operationNotice(); notice != "" {
		notices = append(notices, notice)
	}
	for _, reservation := range notices {
		if err := providerrepo.Notice(reservation); err != nil {
			t.Errorf("providerrepo.Notice: %v", err)
		}
	}
	for _, problem := range slices.Concat(k.Missing(), k.publicationMissing(), k.acceptanceMissing()) {
		t.Error(problem)
	}
}
