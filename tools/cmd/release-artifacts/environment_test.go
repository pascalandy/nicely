package main

import (
	"slices"
	"testing"
)

func TestChildEnvDropsServiceKeys(t *testing.T) {
	t.Setenv("EXAMPLE_API_KEY", "fake")
	t.Setenv("EXAMPLE_SETTING", "kept")
	env := childEnv([]string{"GOOS=linux"})
	if slices.Contains(env, "EXAMPLE_API_KEY=fake") {
		t.Error("a build received a service key")
	}
	if !slices.Contains(env, "EXAMPLE_SETTING=kept") || env[len(env)-1] != "GOOS=linux" {
		t.Error("a build lost its settings")
	}
}
