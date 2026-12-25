package xorriso

import (
	"context"

	"github.com/pascalandy/nicely/providers/xorriso/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func create(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	return tool.Create(ctx, call, client.CreateRequest{
		Target: t, Source: call.Args[1], Place: optional(call, 2, ""), VolumeID: call.Flags["volume-id"],
		Joliet: call.Flags["joliet"] == "true", Exclude: call.Lists["exclude"],
	})
}

func mkisofs(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	return tool.Mkisofs(ctx, call, client.MkisofsRequest{
		Target: t, Source: call.Args[1], VolumeID: call.Flags["volume-id"], Joliet: call.Flags["joliet"] == "true",
		BootImage: call.Flags["boot-image"], EFIImage: call.Flags["efi-image"],
	})
}

func add(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	return tool.Add(ctx, call, call.Args[0], call.Args[2], optional(call, 3, ""), t)
}

// part reads the arguments <offset> <count>.
func part(call provider.Call, index int) (client.Range, error) {
	offset, err := integer(call.Args[index])
	if err != nil {
		return client.Range{}, err
	}
	count, err := integer(call.Args[index+1])
	return client.Range{Offset: offset, Count: count}, err
}

func addBytes(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	bytes, err := part(call, 3)
	if err != nil {
		return client.Written{}, err
	}
	return tool.AddBytes(ctx, call, call.Args[0], call.Args[2], bytes, call.Args[5], t)
}

func update(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	return tool.Update(ctx, call, call.Args[0], call.Args[2], call.Args[3], t)
}

func remove(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	return tool.Remove(ctx, call, call.Args[0], call.Args[2:], t)
}

func move(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	return tool.Move(ctx, call, call.Args[0], call.Args[2], call.Args[3], t)
}

func clone(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	return tool.Clone(ctx, call, call.Args[0], call.Args[2], call.Args[3], t)
}

func makeFolder(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	return tool.MakeFolder(ctx, call, call.Args[0], call.Args[2], t)
}

func symlink(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	return tool.Link(ctx, call, call.Args[0], call.Args[2], call.Args[3], t)
}

func set(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	return tool.Set(ctx, call, call.Args[0], call.Args[2], client.Settings{
		Mode: call.Flags["mode"], Owner: call.Flags["owner"], Group: call.Flags["group"], Modified: call.Flags["modified"],
		ACL: call.Flags["acl"], Flags: call.Flags["chattr"], Project: call.Flags["project"],
		Extended: call.Lists["xattr"], Recursive: call.Flags["recursive"] == "true",
	}, t)
}

func hide(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	return tool.Hide(ctx, call, call.Args[0], call.Args[2], t)
}

func filter(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	kind := call.Flags["with"]
	if kind == "" {
		kind = "gzip"
	}
	return tool.Filter(ctx, call, call.Args[0], call.Args[2], kind, t)
}

func label(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	var labels []client.Label
	for _, text := range []struct{ flag, command string }{
		{"volume-id", "-volid"},
		{"publisher", "-publisher"},
		{"application-id", "-application_id"},
		{"system-id", "-system_id"},
		{"volume-set-id", "-volset_id"},
	} {
		if value, given := call.Flags[text.flag]; given {
			labels = append(labels, client.Label{Command: text.command, Value: value})
		}
	}
	return tool.SetLabels(ctx, call, call.Args[0], labels, t)
}

func setBoot(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	return tool.SetBoot(ctx, call, call.Args[0], call.Args[2], call.Flags["efi"] == "true", t)
}

func removeBoot(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	return tool.RemoveBoot(ctx, call, call.Args[0], t)
}

func appendPartition(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	return tool.AppendPartition(ctx, call, call.Args[0], call.Args[2], call.Args[3], call.Args[4], t)
}

func appendSession(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	return tool.AppendSession(ctx, call, call.Args[0], call.Args[2], optional(call, 3, ""), t)
}

func revertSession(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	session, err := integer(call.Args[2])
	if err != nil {
		return client.Written{}, err
	}
	return tool.RevertSession(ctx, call, call.Args[0], session, t)
}

func blank(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	return tool.Blank(ctx, call, call.Args[0], t)
}

func extractFile(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	return tool.ExtractFile(ctx, call, call.Args[0], call.Args[1], 0, t)
}

func extractBytes(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	bytes, err := part(call, 2)
	if err != nil {
		return client.Written{}, err
	}
	return tool.ExtractBytes(ctx, call, call.Args[0], call.Args[1], bytes, t)
}

func joinFiles(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	return tool.Join(ctx, call, call.Args[0], call.Args[2:], t)
}

func paste(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
	offset, err := integer(call.Args[4])
	if err != nil {
		return client.Written{}, err
	}
	return tool.Paste(ctx, call, call.Args[0], call.Args[1], call.Args[2], offset, t)
}

func extract(ctx context.Context, call provider.Call) contract.Outcome {
	session, err := sessionOf(call)
	if err != nil {
		return fail(call, err)
	}
	dryRun := call.Flags["dry-run"] == "true"
	result, err := tool.Extract(ctx, call, call.Args[0], optional(call, 2, "/"), call.Args[1], session, dryRun)
	return extracted(call, result, err, dryRun)
}

func extractBoot(ctx context.Context, call provider.Call) contract.Outcome {
	dryRun := call.Flags["dry-run"] == "true"
	result, err := tool.ExtractBoot(ctx, call, call.Args[0], call.Args[1], dryRun)
	return extracted(call, result, err, dryRun)
}

func extracted(call provider.Call, result client.Extracted, err error, dryRun bool) contract.Outcome {
	if err != nil {
		return fail(call, err)
	}
	shown := fields{"Folder": provider.Display(result.Folder), "Entries": result.Entries, "Size": call.Printer.Size(result.Bytes)}
	data := fields{"directory": result.Folder, "creates_directory": result.Creates}
	if dryRun {
		provider.PrintLine(call, call.Printer.T("xorriso.text.extract_planned", shown))
		data["dry_run"], data["pending_checks"] = true, provider.PendingWrite(call.Printer, false)
		return contract.Outcome{Data: data}
	}
	provider.PrintLine(call, call.Printer.T("xorriso.text.extracted", shown))
	data["entries"], data["bytes_written"], data["names"] = result.Entries, result.Bytes, result.Names
	return contract.Outcome{Data: data}
}
