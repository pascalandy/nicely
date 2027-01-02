package client

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type previous struct {
	info fs.FileInfo
	data []byte
}

type destination struct {
	out  platform.FileOutput
	data []byte
	old  previous
	uid  string
}

// Capture the original directory before Khal chooses output names. A
// symlink is readable as input but never a replacement target.
func inspect(folder string) (map[string]previous, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	files := make(map[string]previous)
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".ics") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}
		data, err := readCalendar(folder + "/" + entry.Name())
		if err != nil {
			return nil, err
		}
		files[entry.Name()] = previous{info, data}
	}
	return files, nil
}

func (d destination) unchanged() bool {
	info, err := os.Lstat(d.out.Path)
	if d.old.info == nil {
		return errors.Is(err, fs.ErrNotExist)
	}
	if err != nil || !info.Mode().IsRegular() || !platform.Unchanged(info, d.old.info) {
		return false
	}
	data, err := readCalendar(d.out.Path)
	return err == nil && bytes.Equal(data, d.old.data)
}

func occupied(call provider.Call, path string) *contract.Outcome {
	o := provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", map[string]any{"Path": provider.Display(path)})
	return &o
}

func (d *destination) check(ctx context.Context, call provider.Call) *contract.Outcome {
	path := d.out.Path
	if call.Path == "khal import" && platform.CheckDistinctPaths(call.Args[1], path) != nil {
		return invalid(call, "alias")
	}
	if d.old.info != nil {
		if !d.old.info.Mode().IsRegular() {
			return invalid(call, "output")
		}
		oldUIDs, valid := scanCalendar(d.old.data, true)
		if !valid || len(oldUIDs) != 1 || oldUIDs[d.uid] == 0 {
			return refusal(call, "KHAL_UID_MISMATCH", "mismatch", path)
		}
	}
	if !d.unchanged() {
		if d.old.info == nil {
			return occupied(call, path)
		}
		return refusal(call, "KHAL_OUTPUT_CONFLICT", "conflict", path)
	}
	err := d.out.Check()
	if errors.Is(err, fs.ErrExist) {
		if d.old.info == nil || call.Flags["force"] != "true" && call.Flags["dry-run"] == "true" {
			return occupied(call, path)
		}
		if call.Flags["force"] != "true" {
			if ok, o := provider.ConfirmOverwrite(ctx, call, path); !ok {
				return &o
			}
		}
		d.out.Replace = true
		err = d.out.Check()
	}
	if err != nil {
		return invalid(call, "output")
	}
	return nil
}

func prepare(call provider.Call) ([]byte, *contract.Outcome) {
	args := call.Args
	if call.Path == "khal import" {
		data, err := readCalendar(args[1])
		if err != nil {
			return nil, invalid(call, "file")
		}
		return data, nil
	}
	start, e := time.Parse(layout, args[2])
	end, f := time.Parse(layout, args[3])
	if e != nil || f != nil {
		return nil, invalid(call, "date")
	}
	if !end.After(start) {
		return nil, invalid(call, "duration")
	}
	if !safeID.MatchString(args[1]) {
		return nil, invalid(call, "uid")
	}
	data := newEvent(args)
	if data == nil {
		return nil, invalid(call, "title")
	}
	return data, nil
}

func save(ctx context.Context, call provider.Call, p wrap.Program, temp string, files map[string]previous) (Result, *contract.Outcome) {
	var r Result
	data, problem := prepare(call)
	if problem != nil {
		return r, problem
	}
	expected := components(data)
	if len(expected) == 0 {
		return r, invalid(call, "damaged")
	}
	input := temp + "/input.ics"
	if os.WriteFile(input, data, 0o600) != nil {
		return r, fail(call, contract.Runtime)
	}
	p.Args = append(p.Args, "import", "--batch", "-a", "local", "--", platform.FileArg(input))
	end, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return r, problem
	}
	if end.Exit != 0 {
		if inputFailure(end.Stderr) {
			return r, invalid(call, "damaged")
		}
		o := end.Failed()
		return r, &o
	}
	if len(bytes.TrimSpace(end.Stderr)) > 0 {
		if inputFailure(end.Stderr) {
			return r, invalid(call, "damaged")
		}
		return r, fail(call, contract.Runtime)
	}
	plans, problem := destinations(ctx, call, temp+"/events", expected, files)
	if problem != nil {
		return r, problem
	}
	return publishAll(ctx, call, call.Args[0], plans)
}

func publishAll(ctx context.Context, call provider.Call, folder string, plans []destination) (Result, *contract.Outcome) {
	var r Result
	for _, d := range plans {
		r.Outputs = append(r.Outputs, d.out.Path)
		r.Overwrite = r.Overwrite || d.out.Replace
		r.Count++
	}
	if call.Flags["dry-run"] == "true" {
		return r, nil
	}
	physical, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return Result{}, fail(call, contract.Runtime)
	}
	stageDir, err := os.MkdirTemp(physical, ".ncly-khal-*")
	if err != nil {
		return Result{}, fail(call, contract.Runtime)
	}
	defer platform.CleanupStage(ctx, stageDir)

	staged := make([]platform.StagedFile, 0, len(plans))
	replaced := make(map[string]bool, len(plans))
	for i, d := range plans {
		stagePath := filepath.Join(stageDir, strconv.Itoa(i)+".ics")
		if err := os.WriteFile(stagePath, d.data, 0o666); err != nil {
			return Result{}, fail(call, contract.Runtime)
		}
		got, err := os.ReadFile(stagePath)
		if err != nil || !bytes.Equal(got, d.data) {
			return Result{}, fail(call, contract.Runtime)
		}
		if err := platform.PreserveGeneratedMode(stagePath, d.out.Path, d.old.info); err != nil {
			return Result{}, fail(call, contract.Runtime)
		}
		if d.old.info != nil {
			replaced[d.out.Path] = true
		}
		staged = append(staged, platform.StagedFile{
			Stage:  stagePath,
			Path:   d.out.Path,
			Before: d.old.info,
		})
	}
	for _, d := range plans {
		if !d.unchanged() {
			if d.old.info == nil {
				return Result{}, occupied(call, d.out.Path)
			}
			return Result{}, refusal(call, "KHAL_OUTPUT_CONFLICT", "conflict", d.out.Path)
		}
	}
	if err := platform.PublishStaged(ctx, staged...); err != nil {
		path := folder
		var pathErr *os.PathError
		if errors.As(err, &pathErr) && pathErr.Path != "" {
			path = pathErr.Path
		}
		switch {
		case errors.As(err, new(*platform.RecoveryError)):
			return Result{}, fail(call, contract.Runtime)
		case errors.Is(err, fs.ErrExist) && !replaced[path]:
			return Result{}, occupied(call, path)
		case errors.Is(err, platform.ErrOutputChanged):
			return Result{}, refusal(call, "KHAL_OUTPUT_CONFLICT", "conflict", path)
		default:
			return Result{}, fail(call, contract.Runtime)
		}
	}
	return r, nil
}

func destinations(ctx context.Context, call provider.Call, dir string, expected map[string]int, files map[string]previous) ([]destination, *contract.Outcome) {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != len(expected) {
		return nil, fail(call, contract.Runtime)
	}
	existing := map[string][]string{}
	for name, old := range files {
		uids, _ := scanCalendar(old.data, false)
		for uid := range uids {
			existing[uid] = append(existing[uid], name)
		}
	}
	var plans []destination
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.HasSuffix(name, ".ics") {
			return nil, fail(call, contract.Runtime)
		}
		data, err := readCalendar(dir + "/" + name)
		got := components(data)
		if err != nil || len(got) != 1 {
			return nil, fail(call, contract.Runtime)
		}
		var uid string
		for k, n := range got {
			uid = k
			if expected[uid] != n {
				return nil, fail(call, contract.Runtime)
			}
			delete(expected, uid)
			for _, other := range existing[uid] {
				if other != name {
					return nil, refusal(call, "KHAL_DUPLICATE_UID", "duplicate", call.Args[0]+"/"+other)
				}
			}
		}
		d := destination{out: platform.FileOutput{Path: call.Args[0] + "/" + name}, data: data, old: files[name], uid: uid}
		if problem := d.check(ctx, call); problem != nil {
			return nil, problem
		}
		plans = append(plans, d)
	}
	return plans, nil
}
