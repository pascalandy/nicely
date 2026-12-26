package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ending holds the last word of each text format that gpsbabel cannot read again. A cut file lacks it.
var ending = map[string]string{"html": "</html>", "vcard": "END:VCARD"}

// verify reads the output again and counts its points. gpsbabel exits 0 when a format cannot hold a point.
func (c Client) verify(ctx context.Context, w *work, r Request, out side, flags []string, files []file, res *Result) error {
	want, found, back := res.Written.Total(), 0, Counts{}
	switch {
	case out.style, out.split, len(out.Reads) == 0:
		// Only the rights of the format tell what it holds.
		found = res.Written.holds(out)
		if out.split && len(files) != res.Written.Waypoints {
			return failed(fmt.Errorf("gpsbabel wrote %d files for %d waypoints", len(files), res.Written.Waypoints))
		}
		if end := ending[out.Name]; end != "" && found > 0 {
			data, err := os.ReadFile(files[0].from)
			if err != nil || !bytes.HasSuffix(bytes.TrimSpace(data), []byte(end)) {
				return failed(errors.Join(errors.New("gpsbabel wrote an output that is cut"), err))
			}
		}
	default:
		res.Verified = true
		for i, f := range files {
			if out.Name == "shape" && filepath.Ext(f.from) != ".shp" {
				continue
			}
			messages, path := w.messages, w.path(fmt.Sprintf("back-%d.gpx", i))
			again, err := c.reread(ctx, w, path, 0, slices.Concat(flags, []string{"-i", out.spec, "-f", f.from})...)
			if err != nil {
				return err
			}
			w.messages = messages
			found += again.Total()
			back.Altitudes, back.Times = back.Altitudes+again.Altitudes, back.Times+again.Times
		}
		res.LostAltitudes, res.LostTimes = max(0, res.Written.Altitudes-back.Altitudes), max(0, res.Written.Times-back.Times)
	}
	if found == 0 {
		return &Refusal{Code: CodeOutputRefused, Path: r.Output, Err: errors.New("the format " + out.Name + " holds none of this data")}
	}
	res.Lost = max(0, want-found)
	if res.Lost > 0 && !r.AllowLoss {
		return &Refusal{Code: CodePointsLost, Path: r.Output, Lost: res.Lost, Err: fmt.Errorf("the format %s holds %d of %d points", out.Name, found, want)}
	}
	return nil
}

// reread loads an output of gpsbabel. A failure means that the output is damaged, so no caller can fix it.
func (c Client) reread(ctx context.Context, w *work, back string, keep int, args ...string) (Counts, error) {
	err := c.run(ctx, w, "", "", append(args, "-o", "gpx,gpxver=1.1", "-F", back)...)
	var refusal *Refusal
	if errors.As(err, &refusal) {
		return Counts{}, failed(fmt.Errorf("gpsbabel cannot read its own output: %w", w.detail()))
	}
	if err != nil {
		return Counts{}, err
	}
	return readGPX(back, keep)
}

// holds counts the points of the kinds that a format writes. A style writes each kind as plain lines.
func (c Counts) holds(out side) int {
	if out.style {
		return c.Total()
	}
	n := 0
	for kind, points := range map[string]int{"waypoints": c.Waypoints, "tracks": c.TrackPoints, "routes": c.RoutePoints} {
		if slices.Contains(out.Writes, kind) {
			n += points
		}
	}
	return n
}

// Show reads one file, and gives its counts, its bounds, and its first points.
func (c Client) Show(ctx context.Context, r Request, keep int) (Counts, []string, error) {
	if _, err := c.ready(ctx); err != nil {
		return Counts{}, nil, err
	}
	w, err := newWork()
	if err != nil {
		return Counts{}, nil, err
	}
	defer w.close()
	in, err := c.read(ctx, w, r, keep)
	return in.counts, w.messages, err
}

// clean says whether a value can stand in the list of options of gpsbabel.
func clean(value string) bool { return !strings.ContainsAny(value, ",\n\r\x00") }
