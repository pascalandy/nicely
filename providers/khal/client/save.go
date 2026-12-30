package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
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
	if d.old.info != nil && !d.old.info.Mode().IsRegular() {
		return invalid(call, "output")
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

func (d destination) publish(call provider.Call) *contract.Outcome {
	_, err := d.out.Publish(func(stage string) error {
		// FileOutput now guards against further changes through the rename.
		if !d.unchanged() {
			return platform.ErrOutputChanged
		}
		return os.WriteFile(stage, d.data, 0o600)
	}, func(src io.Reader) error {
		got, err := io.ReadAll(src)
		if err != nil || !bytes.Equal(got, d.data) {
			return fs.ErrInvalid
		}
		return nil
	})
	switch {
	case errors.Is(err, fs.ErrExist):
		return occupied(call, d.out.Path)
	case errors.Is(err, platform.ErrOutputChanged):
		return refusal(call, "KHAL_OUTPUT_CONFLICT", "conflict", d.out.Path)
	case err != nil:
		return fail(call, contract.Runtime)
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
	return publishAll(call, plans)
}

func publishAll(call provider.Call, plans []destination) (Result, *contract.Outcome) {
	var r Result
	for i, d := range plans {
		if call.Flags["dry-run"] != "true" {
			if problem := d.publish(call); problem != nil {
				return r, problem
			}
			if platform.HasLinks(d.old.info) {
				for j := i + 1; j < len(plans); j++ {
					next := &plans[j]
					next.old.info = platform.AfterReplace(next.out.Path, next.old.info, d.old.info)
				}
			}
		}
		r.Outputs = append(r.Outputs, d.out.Path)
		r.Overwrite = r.Overwrite || d.out.Replace
		r.Count++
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
		for uid := range components(old.data) {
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
		for uid, n := range got {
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
		d := destination{platform.FileOutput{Path: call.Args[0] + "/" + name}, data, files[name]}
		if problem := d.check(ctx, call); problem != nil {
			return nil, problem
		}
		plans = append(plans, d)
	}
	return plans, nil
}
