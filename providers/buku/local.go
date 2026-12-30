package buku

import (
	"context"
	"strconv"

	"github.com/pascalandy/nicely/providers/buku/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func random(ctx context.Context, call provider.Call) (client.Found, error) {
	return tool.Random(ctx, call, call.Flags["database"])
}

func handleTags(ctx context.Context, call provider.Call) contract.Outcome {
	db, tags, err := tool.Tags(ctx, call, call.Flags["database"])
	if err != nil {
		return failure(call, err)
	}
	for _, tag := range tags {
		provider.PrintLine(call, printable(tag.Name)+" ("+strconv.Itoa(tag.Count)+")")
	}
	provider.PrintLine(call, call.Printer.T("buku.text.tags", fields{"Number": len(tags)}))
	return contract.Outcome{Data: fields{"database": db, "count": len(tags), "tags": tags}}
}

func handleOrder(ctx context.Context, call provider.Call) contract.Outcome {
	result, err := tool.Order(ctx, call, target(call), call.Args)
	if err != nil {
		return failure(call, err)
	}
	return changed(call, result, result.Bookmarks, nil)
}
