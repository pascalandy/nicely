package sevenzip

import (
	"github.com/pascalandy/nicely/providers/sevenzip/client"
	"github.com/pascalandy/nicely/sdk/provider"
)

// wrote builds the answer of a command that writes one file.
func (r request) wrote(w client.Written, more fields) answer {
	words := fields{"Output": show(w.Output), "Size": r.size(w.Bytes), "Files": w.Counts.Files}
	data := fields{"output": w.Output, "format": w.Format}
	if r.dry() {
		data["overwrite"] = w.Overwrite
		data["pending_checks"] = provider.PendingWrite(r.Printer, w.Overwrite)
	} else {
		data["bytes_written"] = w.Bytes
		data["files"], data["folders"], data["total_bytes"] = w.Counts.Files, w.Counts.Folders, w.Counts.Bytes
		data["encrypted"] = w.Encrypted
	}
	for key, value := range more {
		data[key] = value
	}
	return answer{data, words}
}

func (r request) creation() client.CreateRequest {
	return client.CreateRequest{
		Target: r.target(r.Args[0]), Inputs: r.Args[1:], Exclude: r.Lists["exclude"], Format: r.Flags["format"],
		Level: r.number("level", 5), EncryptNames: r.on("encrypt-names"), KeepLinks: r.on("keep-links"),
	}
}

func create(r request) (answer, error) {
	req := r.creation()
	w, err := r.client.Create(req)
	if err != nil {
		return answer{}, err
	}
	return r.wrote(w, fields{"level": req.Level, "names_encrypted": req.EncryptNames, "keep_links": req.KeepLinks}), nil
}

func sfx(r request) (answer, error) {
	req := r.creation()
	req.Format, req.SFX = "7z", true
	w, err := r.client.Create(req)
	if err != nil {
		return answer{}, err
	}
	return r.wrote(w, fields{"level": req.Level}), nil
}

func split(r request) (answer, error) {
	req := client.SplitRequest{CreateRequest: r.creation(), VolumeSize: r.Flags["volume-size"]}
	req.Format = "7z"
	w, volumes, err := r.client.Split(req)
	if err != nil {
		return answer{}, err
	}
	more := fields{"level": req.Level, "volume_size": req.VolumeSize}
	if !r.dry() {
		more["volumes"], more["volume_count"] = volumes, len(volumes)
	}
	a := r.wrote(w, more)
	a.words["Volumes"] = len(volumes)
	return a, nil
}

func (r request) change(req client.ChangeRequest) (answer, error) {
	req.Target, req.Archive = r.target(r.Flags["output"]), r.Args[0]
	done, err := r.client.Change(req)
	if err != nil {
		return answer{}, err
	}
	more := fields{"archive": req.Archive, "entries_before": done.Before}
	// A dry run cannot tell what an update leaves, because 7z compares the times during the run.
	if !r.dry() || len(req.Inputs) == 0 {
		more["entries_after"] = done.After
	}
	if !r.dry() && len(req.Inputs) > 0 {
		more["added_files"] = done.Added.Files
	}
	a := r.wrote(done.Written, more)
	a.words["Archive"], a.words["Before"], a.words["After"] = show(req.Archive), done.Before, done.After
	a.words["Added"] = done.Added.Files
	return a, nil
}

func update(r request) (answer, error) {
	return r.change(client.ChangeRequest{Inputs: r.Args[1:], Sync: r.on("sync"), ReplaceOlder: r.on("replace-older")})
}

func remove(r request) (answer, error) { return r.change(client.ChangeRequest{Delete: r.Args[1:]}) }

func rename(r request) (answer, error) {
	return r.change(client.ChangeRequest{From: r.Args[1], To: r.Args[2]})
}

func extract(r request) (answer, error) {
	req := client.ExtractRequest{Archive: r.Args[0], Folder: r.Args[1], Entries: r.Lists["entry"], Flat: r.on("flat"), DryRun: r.dry()}
	done, err := r.client.Extract(req)
	if err != nil {
		return answer{}, err
	}
	data := fields{
		"archive": req.Archive, "folder": req.Folder, "format": done.Format, "flat": req.Flat,
		"files": done.Counts.Files, "folders": done.Counts.Folders, "total_bytes": done.Counts.Bytes, "tool_warnings": done.Warnings,
	}
	if r.dry() {
		data["pending_checks"] = provider.PendingWrite(r.Printer, false)
	}
	return answer{data, fields{"Archive": show(req.Archive), "Folder": show(req.Folder), "Files": done.Counts.Files}}, nil
}

func entry(r request) (answer, error) {
	w, err := r.client.Entry(r.Args[0], r.Args[1], r.target(r.Args[2]))
	if err != nil {
		return answer{}, err
	}
	data := fields{"archive": r.Args[0], "entry": r.Args[1], "output": w.Output, "format": w.Format, "encrypted": w.Encrypted, "tool_warnings": w.Counts.Warnings}
	if r.dry() {
		data["overwrite"], data["pending_checks"] = w.Overwrite, provider.PendingWrite(r.Printer, w.Overwrite)
	} else {
		data["bytes_written"] = w.Bytes
	}
	return answer{data, fields{"Entry": show(r.Args[1]), "Output": show(w.Output), "Size": r.size(w.Bytes)}}, nil
}

func checksums(r request) (answer, error) {
	w, err := r.client.WriteChecksums(r.target(r.Args[0]), r.Args[1:])
	if err != nil {
		return answer{}, err
	}
	a := r.wrote(w, fields{"algorithm": w.Format})
	delete(a.data, "format")
	delete(a.data, "encrypted")
	return a, nil
}
