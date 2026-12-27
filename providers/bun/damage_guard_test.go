package bun

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDamageGuard(t *testing.T) {
	providertest.DamagedFile(t, Provider, "bun install", []byte(original), guard("install"))
	providertest.DamagedFile(t, Provider, "bun add", []byte(emptyProject), guard("add"))
	providertest.DamagedFile(t, Provider, "bun remove", []byte(original), guard("remove"))
	providertest.DamagedFile(t, Provider, "bun update", []byte(original), guard("update"))
}
