package video

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestExtension(t *testing.T) { providertest.Run(t, Provider) }
