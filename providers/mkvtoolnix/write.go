package mkvtoolnix

import (
	"context"
	"errors"

	"github.com/pascalandy/nicely/providers/mkvtoolnix/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// request reads a call. The output comes first, except for split, which has one input.
func request(call provider.Call) client.Request {
	r := client.Request{
		Verb: verb(call), Output: call.Args[0], Inputs: call.Args[1:], Flags: call.Flags, Lists: call.Lists,
		DryRun: call.Flags["dry-run"] == "true", Force: call.Flags["force"] == "true",
	}
	if r.Verb == "split" {
		r.Inputs, r.Output = call.Args[:1], call.Args[1]
	}
	return r
}

// confirmed runs work again when a person allows to replace the output.
func confirmed(ctx context.Context, call provider.Call, r *client.Request, work func() error) (*contract.Outcome, error) {
	err := work()
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) && !r.DryRun && !r.Force {
		yes, denied := provider.ConfirmOverwrite(ctx, call, overwrite.Path)
		if !yes {
			return &denied, nil
		}
		r.Force = true
		err = work()
	}
	return nil, err
}

func plan(call provider.Call, res client.Result) contract.Outcome {
	pending := append(provider.PendingWrite(call.Printer, res.Replaces),
		provider.PendingCheck{ID: "output.content", Message: call.Printer.T("mkvtoolnix.pending.content")})
	if verb(call) == "split" {
		pending = append(pending, provider.PendingCheck{ID: "split.parts", Message: call.Printer.T("mkvtoolnix.pending.parts")})
	}
	say(call, "plan", fields{"Output": provider.Display(res.Path)})
	return contract.Outcome{
		Data: fields{
			"dry_run": true, "output": res.Path, "overwrite": res.Replaces, "track_count": res.Planned, "pending_checks": pending,
		},
		Warnings: notices(call, res.Warnings),
	}
}

func write(ctx context.Context, call provider.Call) contract.Outcome {
	r, res := request(call), client.Result{}
	denied, err := confirmed(ctx, call, &r, func() (err error) {
		res, err = newClient().Write(ctx, call, r)
		return err
	})
	switch {
	case denied != nil:
		return *denied
	case err != nil:
		return failure(call, err)
	case r.DryRun:
		return plan(call, res)
	}
	say(call, "done", fields{"Output": provider.Display(res.Path), "Size": call.Printer.Size(res.Bytes)})
	data := describe(res.Media)
	data["output"], data["bytes_written"], data["webm"] = res.Path, res.Bytes, res.WebM
	data["frame_count"], data["content_bytes"], data["settings_applied"] = res.Frames, res.Content, res.Applied
	return contract.Outcome{Data: data, Warnings: notices(call, res.Warnings)}
}

func split(ctx context.Context, call provider.Call) contract.Outcome {
	r := request(call)
	var made []client.Result
	var lines []string
	denied, err := confirmed(ctx, call, &r, func() (err error) {
		made, lines, err = newClient().Split(ctx, call, r)
		return err
	})
	switch {
	case denied != nil:
		return *denied
	case err != nil:
		return failure(call, err)
	case r.DryRun:
		return plan(call, made[0])
	}
	parts := make([]fields, 0, len(made))
	var frames, size int64
	linked := 0
	for _, res := range made {
		say(call, "done", fields{"Output": provider.Display(res.Path), "Size": call.Printer.Size(res.Bytes)})
		parts = append(parts, fields{
			"output": res.Path, "bytes_written": res.Bytes, "duration_ms": res.DurationMS(), "frame_count": res.Frames,
			"track_count": len(res.Tracks), "chapter_count": res.ChapterCount(),
		})
		frames, size = frames+res.Frames, size+res.Bytes
		if res.Linked() {
			linked++
		}
	}
	return contract.Outcome{
		Data:     fields{"part_count": len(made), "parts": parts, "frame_count": frames, "bytes_written": size, "linked_count": linked},
		Warnings: notices(call, lines),
	}
}
