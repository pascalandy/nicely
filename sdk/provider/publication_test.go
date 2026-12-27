package provider

import (
	"errors"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

func TestPublicationFailure(t *testing.T) {
	if _, ok := PublicationFailure(Call{}, errors.New("other")); ok {
		t.Fatal("unrelated error classified as a conflict")
	}
	out, ok := PublicationFailure(Call{}, platform.ErrOutputChanged)
	if !ok || len(out.Errors) != 1 || out.Errors[0].Code != contract.Runtime || !strings.Contains(out.Errors[0].Message, "Another program") || !strings.Contains(out.Errors[0].Hint, "destination") {
		t.Fatal(out.Errors)
	}
	saved := &platform.RecoveryError{Backups: []string{"/a/first", "/b/second"}}
	out, ok = PublicationFailure(Call{}, errors.Join(platform.ErrOutputChanged, saved))
	if !ok || len(out.Errors) != 1 || !strings.Contains(out.Errors[0].Message, "/a/first") || !strings.Contains(out.Errors[0].Message, "/b/second") || out.Errors[0].Hint == "" {
		t.Fatal(out.Errors)
	}
}

func TestPublicationWarning(t *testing.T) {
	ctx, err := platform.PrepareOutputs(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/" + strings.Repeat("a", 300)
	platform.CleanupStage(ctx, path)
	out := PublicationWarnings(ctx, Call{Path: "demo run"}, contract.Outcome{Data: "ok"})
	if len(out.Warnings) != 1 || out.Warnings[0].Code != "DEMO_CLEANUP_FAILED" || !strings.Contains(out.Warnings[0].Message, path) || out.Data != "ok" || len(out.Errors) != 0 {
		t.Fatalf("%+v", out)
	}
}
