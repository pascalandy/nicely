package xorriso

import (
	"context"
	"time"

	"github.com/pascalandy/nicely/providers/xorriso/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// sessionOf reads --session. Zero stands for the newest session.
func sessionOf(call provider.Call) (int64, error) {
	text, given := call.Flags["session"]
	if !given || text == "" {
		return 0, nil
	}
	session, err := integer(text)
	if err == nil && session < 1 {
		err = &client.SubjectError{Reason: client.BadValue, Subject: text}
	}
	return session, err
}

func say(call provider.Call, id string, data fields) {
	provider.PrintLine(call, call.Printer.T("xorriso.text."+id, data))
}

func info(ctx context.Context, call provider.Call) contract.Outcome {
	im, err := tool.Read(ctx, call, call.Args[0], 0)
	if err != nil {
		return fail(call, err)
	}
	sessions := make([]fields, len(im.Sessions))
	for i, s := range im.Sessions {
		sessions[i] = fields{"number": s.Number, "start_block": s.Start, "blocks": s.Blocks, "volume_id": s.VolumeID}
	}
	bios, efi := im.Platforms()
	say(call, "info", fields{
		"Volume": provider.Display(im.VolumeID), "Size": call.Printer.Size(im.Bytes),
		"Entries": len(im.Nodes), "Sessions": len(sessions),
	})
	return contract.Outcome{Data: fields{
		"image": call.Args[0], "bytes": im.Bytes, "entries": len(im.Nodes), "volume_id": im.VolumeID, "volume_set_id": im.VolumeSetID,
		"publisher": im.Publisher, "preparer": im.Preparer, "application_id": im.Application, "system_id": im.System,
		"created": im.Created, "joliet": im.Joliet, "rock_ridge": im.RockRidge, "bios_boot_images": bios,
		"efi_boot_images": efi, "partitions": im.Partitions(), "session_count": len(sessions), "sessions": sessions,
	}}
}

var types = map[byte]string{'-': "file", 'd': "directory", 'l': "symlink", 'e': "boot_catalog"}

func listing(ctx context.Context, call provider.Call) contract.Outcome {
	session, err := sessionOf(call)
	if err != nil {
		return fail(call, err)
	}
	im, names, err := tool.Matching(ctx, call, call.Args[0], optional(call, 1, "/"), call.Flags["name"], session)
	if err != nil {
		return fail(call, err)
	}
	entries, total := make([]fields, len(names)), int64(0)
	for i, name := range names {
		node := im.Nodes[name]
		kind, known := types[node.Type]
		if !known {
			kind = "other"
		}
		total += node.Size
		entries[i] = fields{
			"path": name, "type": kind, "size": node.Size, "mode": node.Mode,
			"owner": node.Owner, "group": node.Group, "modified": node.Modified.Format(time.RFC3339),
		}
		if node.Target != "" {
			entries[i]["target"] = node.Target
		}
		say(call, "entry", fields{"Name": provider.Display(name), "Kind": kind, "Size": call.Printer.Size(node.Size)})
	}
	say(call, "listed", fields{"Entries": len(names), "Size": call.Printer.Size(total)})
	return contract.Outcome{Data: fields{"image": call.Args[0], "entry_count": len(names), "content_bytes": total, "entries": entries}}
}

func usage(ctx context.Context, call provider.Call) contract.Outcome {
	rows, err := tool.Usage(ctx, call, call.Args[0], optional(call, 1, "/"))
	if err != nil {
		return fail(call, err)
	}
	folders := make([]fields, len(rows))
	for i, row := range rows {
		folders[i] = fields{"path": row.Path, "bytes": row.Bytes}
		say(call, "usage", fields{"Name": provider.Display(row.Path), "Size": call.Printer.Size(row.Bytes)})
	}
	return contract.Outcome{Data: fields{"image": call.Args[0], "total_bytes": rows[len(rows)-1].Bytes, "row_count": len(rows), "rows": folders}}
}

func bootRecords(ctx context.Context, call provider.Call) contract.Outcome {
	im, err := tool.Read(ctx, call, call.Args[0], 0)
	if err != nil {
		return fail(call, err)
	}
	images := make([]fields, len(im.Boot))
	for i, boot := range im.Boot {
		images[i] = fields{"number": boot.Number, "platform": boot.Platform, "path": boot.Path, "load_sectors": boot.LoadSectors}
		say(call, "boot_image", fields{"Number": boot.Number, "Platform": boot.Platform, "Name": provider.Display(boot.Path)})
	}
	say(call, "boot_images", fields{"Total": len(images)})
	return contract.Outcome{Data: fields{"image": call.Args[0], "bootable": len(images) > 0, "boot_image_count": len(images), "boot_images": images}}
}

func systemArea(ctx context.Context, call provider.Call) contract.Outcome {
	im, err := tool.Read(ctx, call, call.Args[0], 0)
	if err != nil {
		return fail(call, err)
	}
	report := append([]string{}, im.SystemArea...)
	for _, line := range report {
		say(call, "line", fields{"Line": provider.Display(line)})
	}
	say(call, "system_area", fields{"Total": im.Partitions()})
	return contract.Outcome{Data: fields{"image": call.Args[0], "present": len(report) > 0, "partitions": im.Partitions(), "report": report}}
}

func check(ctx context.Context, call provider.Call) contract.Outcome {
	health, err := tool.Check(ctx, call, call.Args[0])
	if err != nil {
		return fail(call, err)
	}
	healthy := health.Bad == 0 && health.Missing == 0 && health.TagsFailed == 0
	id := "healthy"
	if !healthy {
		id = "damaged"
	}
	say(call, id, fields{"Good": health.Good, "Bad": health.Bad, "Missing": health.Missing, "Failed": health.TagsFailed})
	return contract.Outcome{Data: fields{
		"image": call.Args[0], "healthy": healthy, "good_blocks": health.Good, "bad_blocks": health.Bad,
		"untested_blocks": health.Untested, "missing_blocks": health.Missing,
		"checksums_matched": health.TagsMatched, "checksums_failed": health.TagsFailed,
	}}
}

func verifyFiles(ctx context.Context, call provider.Call) contract.Outcome {
	found, err := tool.Verify(ctx, call, call.Args[0], optional(call, 1, "/"))
	if err != nil {
		return fail(call, err)
	}
	for _, name := range found.Mismatched {
		say(call, "mismatch", fields{"Name": provider.Display(name)})
	}
	id := "files_differ"
	switch {
	case !found.Recorded:
		id = "no_checksums"
	case len(found.Mismatched) == 0:
		id = "files_match"
	}
	say(call, id, fields{"Total": len(found.Mismatched)})
	return contract.Outcome{Data: fields{
		"image": call.Args[0], "recorded": found.Recorded, "matches": found.Recorded && len(found.Mismatched) == 0,
		"mismatch_count": len(found.Mismatched), "mismatched": append([]string{}, found.Mismatched...),
	}}
}

func compare(ctx context.Context, call provider.Call) contract.Outcome {
	found, same, err := tool.Compare(ctx, call, call.Args[0], call.Args[1], optional(call, 2, "/"))
	if err != nil {
		return fail(call, err)
	}
	differences := make([]fields, len(found))
	for i, difference := range found {
		differences[i] = fields{"path": difference.Path, "kind": difference.Kind}
		say(call, "difference", fields{"Name": provider.Display(difference.Path), "Kind": difference.Kind})
	}
	id := "identical"
	switch {
	case !same:
		id = "different"
	case len(found) > 0:
		id = "same_content"
	}
	say(call, id, fields{"Total": len(found)})
	return contract.Outcome{Data: fields{
		"image": call.Args[0], "local": call.Args[1], "identical": len(found) == 0, "same_content": same,
		"difference_count": len(found), "differences": differences,
	}}
}

func attributes(ctx context.Context, call provider.Call) contract.Outcome {
	found, err := tool.Attributes(ctx, call, call.Args[0], call.Args[1])
	if err != nil {
		return fail(call, err)
	}
	extended := make([]fields, len(found.Extended))
	for i, attribute := range found.Extended {
		extended[i] = fields{"name": attribute.Name, "value": attribute.Value}
		say(call, "line", fields{"Line": provider.Display(attribute.Name + "=" + attribute.Value)})
	}
	for _, line := range found.ACL {
		say(call, "line", fields{"Line": provider.Display(line)})
	}
	say(call, "attributes", fields{"Name": provider.Display(found.Entry), "Flags": provider.Display(found.Flags), "Project": found.Project})
	return contract.Outcome{Data: fields{
		"image": call.Args[0], "path": found.Entry, "acl": append([]string{}, found.ACL...), "acl_count": len(found.ACL),
		"xattrs": extended, "xattr_count": len(extended), "chattr": found.Flags, "project": found.Project,
		"filters": append([]string{}, found.Filters...), "filter_count": len(found.Filters),
	}}
}

func mountCommand(ctx context.Context, call provider.Call) contract.Outcome {
	command, err := tool.MountCommand(ctx, call, call.Args[0], call.Args[1])
	if err != nil {
		return fail(call, err)
	}
	provider.PrintLine(call, command)
	return contract.Outcome{Data: fields{"image": call.Args[0], "directory": call.Args[1], "command": command, "mounted": false}}
}
