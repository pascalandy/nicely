package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
)

// known gives the option lists that the rules of the steps name.
func known() []Filter {
	add := func(kind string, names ...string) []Option {
		var list []Option
		for _, name := range names {
			list = append(list, Option{Name: name, Type: kind})
		}
		return list
	}
	join := func(lists ...[]Option) []Option {
		var all []Option
		for _, list := range lists {
			all = append(all, list...)
		}
		return all
	}
	return []Filter{
		{Name: "arc", Options: join(add("file", "file"), add("boolean", "rte", "trk"), add("string", "distance"))},
		{Name: "radius", Options: join(add("float", "lat", "lon"), add("string", "distance"))},
		{Name: "polygon", Options: add("file", "file")},
		{Name: "position", Options: add("string", "distance")},
		{Name: "duplicate", Options: add("boolean", "shortname", "location", "all")},
		{Name: "height", Options: join(add("string", "add"), add("boolean", "wgs84tomsl"))},
		{Name: "interpolate", Options: join(add("float", "time"), add("string", "distance"), add("boolean", "route"))},
		{Name: "simplify", Options: join(add("integer", "count"), add("string", "error"), add("boolean", "length", "relative"))},
		{Name: "resample", Options: add("integer", "decimate")},
		{Name: "nuketypes", Options: add("boolean", "waypoints")},
		{Name: "sort", Options: add("boolean", "shortname", "time", "trkname")},
		{Name: "discard", Options: join(add("float", "hdop", "vdop"), add("boolean", "hdopandvdop"))},
		{Name: "transform", Options: join(add("string", "wpt", "rte"), add("boolean", "del"))},
		{Name: "track", Options: join(add("boolean", "pack"), add("string", "split", "title"))},
		{Name: "stack", Options: join(add("boolean", "push", "pop", "swap", "copy", "append", "discard"), add("integer", "depth"))},
		{Name: "bend"},
	}
}

func TestSteps(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("line", []byte("1 1 #break\n\n2 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for text, good := range map[string]bool{
		"arc,file=line,distance=1km": true, "arc,rte,distance=1": true, "arc,file=line": false, "arc,distance=1": false, "arc,rte,trk,distance=1": false,
		"radius,lat=1,lon=2,distance=1.5mi": true, "radius,lat=91,lon=2,distance=1": false, "radius,lat=1,lon=181,distance=1": false, "radius,lat=1,lon=2,distance=-1": false, "radius,lat=1,lon=2,distance=1xx": false, "radius,lat=1,lon=2,distance=": false, "radius,lat=nan,lon=2,distance=1": false,
		"polygon": false, "position": false, "position,distance=1ft": true, "duplicate": false, "duplicate,all": false, "duplicate,location": true, "duplicate,location=0": false,
		"height": false, "height,add=-3.5f": true, "height,add=zz": false, "interpolate": false, "interpolate,time=1,distance=1": false, "interpolate,route,time=1": false, "interpolate,route,distance=1": true,
		"simplify": false, "simplify,count=2,error=1": false, "simplify,count=2,length,relative": false, "simplify,count=2": true, "resample": false, "nuketypes": false, "nuketypes,waypoints=0": false,
		"sort": false, "sort,shortname,time": false, "sort,shortname,trkname": true, "discard": false, "discard,hdop=1,hdopandvdop": false, "discard,hdop=1,vdop=2,hdopandvdop": true,
		"transform": false, "transform,wpt=wpt": false, "transform,wpt=zzz": false, "transform,wpt=trk,rte=wpt": false, "transform,wpt=trk,del": true, "track": false, "track,split": true, "track,split=": true, "track,title": false, "track,pack,pack": false,
		"stack": false, "stack,pop": false, "stack,push": false, "stack,push,pop": false, "stack,push,copy|stack,pop,append": true, "stack,push|stack,swap,depth=2|stack,pop": false, "stack,push,append|stack,pop": false, "stack,push|stack,swap|stack,pop,discard": true, "stack,push|stack,pop,append,discard": false,
		"bend": true, "": false,
	} {
		w, err := newWork()
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = parseSteps(w, chain(text), known())
		w.close()
		var refusal *Refusal
		if good != (err == nil) || err != nil && (!errors.As(err, &refusal) || refusal.Code != contract.UsageInvalid) {
			t.Errorf("%q: got %v", text, err)
		}
	}
}

func chain(text string) []string {
	var steps []string
	start := 0
	for i, r := range text + "|" {
		if r == '|' {
			steps, start = append(steps, text[start:i]), i+1
		}
	}
	return steps
}

func TestVertices(t *testing.T) {
	dir := t.TempDir()
	for text, good := range map[string]bool{
		"1 1\n1 2\n2 2\n1 1\n": true, "# a\n1 1\n1 2\n2 2\n1 1\n# hole\n3 3\n3 4\n4 4\n3 3": true, "1 1\n1 2\n2 2\n": false, "1 1\n1 2\n1 1\n": false,
		"": false, "# only\n": false, "1\n": false, "x y\n": false, "91 1\n": false, "1 181\n": false, "NaN 1\n": false, "1 1 1\n": false,
	} {
		from := filepath.Join(dir, "in")
		if err := os.WriteFile(from, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		err := copyVertices(from, filepath.Join(dir, "out"), true)
		var refusal *Refusal
		if good != (err == nil) || err != nil && (!errors.As(err, &refusal) || refusal.Code != CodeInvalidVertices) {
			t.Errorf("%q: got %v", text, err)
		}
	}
}

// TestTarget proves that a file that appears or changes during the work stays as the other program left it.
func TestTarget(t *testing.T) {
	put := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	yes := func(string) error { return nil }
	for name, tc := range map[string]struct {
		consent Consent
		old     string
		late    func()
		want    contract.Code
	}{
		"no consent":            {Consent{}, "old", nil, contract.ConfirmationRequired},
		"force":                 {Consent{Force: true}, "old", nil, ""},
		"force, late change":    {Consent{Force: true}, "old", func() { put("out.a", "late one") }, CodeOutputConflict},
		"force, late file":      {Consent{Force: true}, "", func() { put("out.a", "late") }, CodeOutputConflict},
		"force, late removal":   {Consent{Force: true}, "old", func() { _ = os.Remove("out.a") }, ""},
		"yes":                   {Consent{Ask: yes}, "old", nil, ""},
		"yes to the late file":  {Consent{Ask: yes}, "old", func() { put("out.a", "late one") }, ""},
		"no":                    {Consent{Ask: func(string) error { return usage("output", "no") }}, "old", nil, contract.UsageInvalid},
		"change after the yes":  {Consent{Ask: func(path string) error { put(path, "changed"); return nil }}, "old", nil, CodeOutputConflict},
		"new file":              {Consent{}, "", nil, ""},
		"new file, late writer": {Consent{}, "", func() { put("out.a", "late") }, contract.ConfirmationRequired},
	} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			put("from", "new")
			if tc.old != "" {
				put("out.a", tc.old)
			}
			target := newTarget("out.b", tc.consent, false)
			if tc.late != nil {
				tc.late()
			}
			before, _ := os.ReadFile("out.a")
			files := []file{{"from", "out.a"}}
			_, err := target.check(files, nil)
			if err == nil {
				_, err = target.publish(files)
			}
			var refusal *Refusal
			if tc.want == "" && err != nil || tc.want != "" && (!errors.As(err, &refusal) || refusal.Code != tc.want) {
				t.Fatalf("got %v", err)
			}
			want := "new"
			if tc.want != "" {
				want = string(before)
			}
			if name == "change after the yes" {
				want = "changed"
			}
			if after, err := os.ReadFile("out.a"); err != nil || string(after) != want {
				t.Fatalf("the file holds %q", after)
			}
		})
	}
}

// TestChangeAtTheEnd writes the file between the check and the publication.
func TestChangeAtTheEnd(t *testing.T) {
	t.Chdir(t.TempDir())
	for path, text := range map[string]string{"from": "new", "to": "old"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	target, files := newTarget("to", Consent{Force: true}, false), []file{{"from", "to"}}
	if n, err := target.check(files, nil); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if err := os.WriteFile("to", []byte("late work"), 0o600); err != nil {
		t.Fatal(err)
	}
	var refusal *Refusal
	if _, err := target.publish(files); !errors.As(err, &refusal) || refusal.Code != CodeOutputConflict {
		t.Fatalf("got %v", err)
	}
	if data, _ := os.ReadFile("to"); string(data) != "late work" {
		t.Fatalf("the late work is lost: %q", data)
	}
}

func TestReadLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "in")
	if err := os.WriteFile(path, make([]byte, 1_000_000), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readLimit([]string{path, "none"}); got != readTime+5*time.Second {
		t.Errorf("got %s", got)
	}
}

// TestEndlessRead stops a gpsbabel that loops on its input, and blames the input.
func TestEndlessRead(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "gpsbabel"), []byte("#!/bin/sh\n[ \"$1\" = -V ] && { echo 'GPSBabel Version 1.10.0'; exit 0; }\nexec /bin/sleep 20\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	w, err := newWork()
	if err != nil {
		t.Fatal(err)
	}
	defer w.close()
	w.limit = 200 * time.Millisecond
	manifest, err := os.ReadFile("../manifest.toml")
	if err != nil {
		t.Fatal(err)
	}
	c := Client{Manifest: manifest}
	var refusal *Refusal
	if err := c.run(t.Context(), w, CodeInvalidInput, "in.csv", "-i", "csv"); !errors.As(err, &refusal) || refusal.Code != CodeInvalidInput || refusal.Path != "in.csv" {
		t.Fatalf("got %v", err)
	}
}

// TestScan accepts each legal end and fill byte, and refuses a cut photo.
func TestScan(t *testing.T) {
	const top = "\xff\xd8\xff\xdb\x00\x04qt\xff\xc0\x00\x04sf"
	const coded = "\xff\xda\x00\x02ab"
	for name, tc := range map[string]struct {
		photo string
		good  bool
	}{
		"plain":                 {top + coded + "\xff\xd9", true},
		"one byte after":        {top + coded + "\xff\xd9x", true},
		"text after":            {top + coded + "\xff\xd9 trailer", true},
		"fill before the end":   {top + coded + "\xff\xff\xff\xd9", true},
		"fill before a restart": {top + coded + "\xff\xff\xd0cd\xff\xd9", true},
		"fill before a segment": {top + "\xff" + coded + "\xff\xd9", true},
		"coded 255":             {top + coded + "\xff\x00\xff\xd9", true},
		"two scans":             {top + coded + "\xff\xc4\x00\x03h" + coded + "\xff\xd9", true},
		"no end":                {top + coded, false},
		"half an end":           {top + coded + "\xff", false},
		"cut second scan":       {top + coded + "\xff\xda\x00", false},
		"no scan":               {top + "\xff\xd9", false},
		"text for a segment":    {top + "zz" + coded + "\xff\xd9", false},
	} {
		if _, err := scan([]byte(tc.photo)); (err == nil) != tc.good {
			t.Errorf("%s: got %v", name, err)
		}
	}
}
