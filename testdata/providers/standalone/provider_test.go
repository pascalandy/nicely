package standalone

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProvider(t *testing.T) {
	providertest.Run(t, Provider)
}
