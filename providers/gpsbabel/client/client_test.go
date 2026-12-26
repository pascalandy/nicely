package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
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

// TestPublish proves that a file that appears or changes stays as the other program left it.
func TestPublish(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, path := range []string{"from", "to"} {
		if err := os.WriteFile(path, []byte(path), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var refusal *Refusal
	if _, err := publish([]file{{"from", "to"}}, nil); !errors.As(err, &refusal) || refusal.Code != contract.ConfirmationRequired {
		t.Errorf("got %v", err)
	}
	if err := outputError("to", platform.ErrOutputChanged, nil); !errors.As(err, &refusal) || refusal.Code != CodeOutputConflict {
		t.Errorf("got %v", err)
	}
	if data, err := os.ReadFile("to"); err != nil || string(data) != "to" {
		t.Errorf("the file changed: %q %v", data, err)
	}
	if size, err := publish([]file{{"from", "to"}}, []string{"to"}); err != nil || size != 4 {
		t.Errorf("got %d %v", size, err)
	}
}
