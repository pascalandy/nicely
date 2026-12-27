package bun

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestPrivateGuard(t *testing.T) {
	install := guard("install")(t, []byte(original)).Call
	providertest.PrivateOutput(t, Provider, "bun install", install, install.Args[1])
	add := guard("add")(t, []byte(emptyProject)).Call
	providertest.PrivateOutput(t, Provider, "bun add", add, add.Args[2])
	remove := guard("remove")(t, []byte(original)).Call
	providertest.PrivateOutput(t, Provider, "bun remove", remove, remove.Args[2])
	update := guard("update")(t, []byte(original)).Call
	providertest.PrivateOutput(t, Provider, "bun update", update, update.Args[3])
}
