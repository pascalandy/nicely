package client

import (
	"context"
	"os"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Repack writes archives again in another format, and compares both contents before the publication.
func (c Client) Repack(ctx context.Context, call provider.Call, r PackRequest) ([]Packed, error) {
	if err := c.Check(ctx, call); err != nil {
		return nil, err
	}
	all, err := r.plans()
	if err != nil {
		return nil, err
	}
	old := map[string]archive{}
	for _, p := range all {
		a, err := c.open(ctx, call, p.Inputs[0], "")
		if err != nil {
			return nil, err
		}
		if a.f.name == p.f.name {
			return nil, invalid("same_format", "both archives have the format %s", a.f.name)
		}
		if !a.f.stream() && p.f.stream() {
			return nil, invalid("bundle", "the format %s holds one file", p.f.name)
		}
		if p.f.shape == "ar" {
			return nil, unsupported("folder_in_ar", p.Path)
		}
		if err := c.helpers(ctx, call, append(p.f.writers, p.f.readers...)...); err != nil {
			return nil, err
		}
		old[p.Path] = a
	}
	return c.produce(r, all, func(p plan, work string) (Packed, error) {
		a := old[p.Path]
		res := Packed{From: a.f.name, Before: a.size, stage: work + "/result." + p.f.name}
		before := work + "/before"
		if err := os.Mkdir(before, 0o700); err != nil {
			return res, err
		}
		from, err := c.unpack(ctx, call, a, ExtractRequest{Direct: true}, before)
		if err != nil {
			return res, err
		}
		if from.Links > 0 && !p.f.links {
			return res, unsupported("links_lost", a.path)
		}
		err = within(work, func() error {
			_, err := c.run(ctx, call, a.path, nil, "--quiet", "--repack", "--", a.abs, "result."+p.f.name)
			return err
		})
		if err != nil {
			return res, packing(p.Path, err)
		}
		made, err := c.reopen(ctx, call, p, res.stage, work+"/check")
		if err != nil {
			return res, err
		}
		res.Totals = made.Totals
		if p.f.stream() {
			return res, sameContent(p.Path, from.members[0].path, made.members[0].path)
		}
		return res, sameTree(p.Path, from.members, made.members)
	})
}
