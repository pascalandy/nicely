package sqliteutils

import (
	"context"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"

	"github.com/pascalandy/nicely/sdk/provider"
)

func TestCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func handle(ctx context.Context, c provider.Call) contract.Outcome {
	return Provider.Handlers[c.Path](ctx, c)
}
