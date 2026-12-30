package client

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// maxLog bounds the log of last-position. gpsbabel writes the whole output again for each position.
const maxLog = 1_000_000

// maxPhoto bounds the photo, which the provider compares in memory.
const maxPhoto = 200_000_000

// PhotoRequest describes a photo to tag.
type PhotoRequest struct {
	Photo, Data, From, Output string
	Name, Offset              string
	Frame                     int64
	Dry                       bool
	Consent                   Consent
}

// Place is one position, with the files of the call.
type Place struct {
	Point
	Points          int
	Replaces, Bytes int64
}

var offset = regexp.MustCompile(`^[+-]([01][0-9]|2[0-3]):[0-5][0-9]$`)

// TagPhoto writes a copy of a JPEG photo with the position of the point that matches its time or a name.
func (c Client) TagPhoto(ctx context.Context, r PhotoRequest) (Place, error) {
	var res Place
	if _, err := c.ready(ctx); err != nil {
		return res, err
	}
	if err := checkInput("input", r.Photo); err != nil {
		return res, err
	}
	switch {
	case !clean(r.Name):
		return res, usage("name", "--name cannot hold a comma or a line end")
	case r.Offset != "" && !offset.MatchString(r.Offset):
		return res, usage("offset", "--offset needs the form +HH:MM or -HH:MM")
	case r.Frame < 0 || r.Frame > 86400:
		return res, usage("frame", "--frame must be from 0 to 86400")
	}
	if info, err := os.Stat(r.Photo); err != nil || info.Size() > maxPhoto {
		return res, usage("input", "the photo is larger than 200 MB")
	}
	photo, err := os.ReadFile(r.Photo)
	if err != nil {
		return res, failed(err)
	}
	picture, err := scan(photo)
	if err != nil {
		return res, &Refusal{Code: CodeInvalidInput, Path: r.Photo, Err: err}
	}
	t := newTarget(r.Output, r.Consent, r.Dry)
	w, err := newWork()
	if err != nil {
		return res, err
	}
	defer w.close()
	in, err := c.read(ctx, w, Request{Inputs: []string{r.Data}, From: r.From}, 0)
	if err != nil {
		return res, err
	}
	if err := os.WriteFile(w.path("photo"), photo, 0o600); err != nil {
		return res, failed(err)
	}
	spec := fmt.Sprintf("exif,frame=%d", r.Frame)
	if r.Name != "" {
		spec += ",name=" + r.Name
	}
	if r.Offset != "" {
		spec += ",offset=" + r.Offset
	}
	args := slices.Concat(in.counts.flags(), in.args, []string{"-o", spec, "-F", w.path("photo")})
	if err := c.run(ctx, w, CodeInvalidInput, r.Photo, args...); err != nil {
		return res, err
	}
	// Without a match, gpsbabel exits 0 and writes no file.
	tagged, err := os.ReadFile(w.path("photo.jpg"))
	if errors.Is(err, os.ErrNotExist) {
		return res, &Refusal{Code: CodeNoMatch, Path: r.Photo, Err: w.detail()}
	}
	if err != nil {
		return res, failed(err)
	}
	if again, err := scan(tagged); err != nil || !bytes.Equal(picture, again) {
		return res, failed(errors.New("the tagged photo does not hold the same picture"))
	}
	back, err := c.reread(ctx, w, w.path("back.gpx"), 1, "-w", "-i", "exif", "-f", w.path("photo.jpg"))
	if err != nil {
		return res, err
	}
	if back.Waypoints != 1 {
		return res, failed(errors.New("the tagged photo has no position"))
	}
	res.Point, res.Points = back.Points[0], in.counts.Total()
	return res, res.save(t, []file{{w.path("photo.jpg"), r.Output}}, []string{r.Photo, r.Data})
}

// scan gives the picture data of a JPEG file, from the start of its first scan to the end of the file.
// It walks over each segment, so an end mark inside a thumbnail does not count.
func scan(data []byte) ([]byte, error) {
	bad := errors.New("the file is no complete JPEG photo")
	if !bytes.HasPrefix(data, []byte{0xff, 0xd8}) {
		return nil, bad
	}
	first, frame, table, coded := 0, false, false, false
	for at := 2; at+2 <= len(data); {
		mark := data[at+1]
		switch {
		case coded && (data[at] != 0xff || mark == 0), mark == 0xff && data[at] == 0xff, coded && mark >= 0xd0 && mark <= 0xd7:
			// A coded byte, a fill byte before a mark, or a restart in the coded picture.
			at++
			continue
		case data[at] != 0xff:
			return nil, bad
		case mark == 0xd9:
			if first == 0 {
				return nil, bad
			}
			return data[first:], nil
		case at+4 > len(data):
			return nil, bad
		}
		size := int(binary.BigEndian.Uint16(data[at+2:]))
		if size < 2 || at+2+size > len(data) {
			return nil, bad
		}
		table = table || mark == 0xdb
		// SOF0 to SOF15, without DHT, JPG and DAC.
		frame = frame || mark >= 0xc0 && mark <= 0xcf && mark != 0xc4 && mark != 0xc8 && mark != 0xcc
		coded = mark == 0xda
		if coded && (!frame || !table) {
			return nil, bad
		}
		if coded && first == 0 {
			first = at
		}
		at += 2 + size
	}
	return nil, bad
}

func (p *Place) save(t *target, files []file, inputs []string) (err error) {
	if p.Replaces, err = t.check(files, inputs); err == nil && !t.dry {
		p.Bytes, err = t.publish(files)
	}
	return err
}

// LastPosition feeds a log of NMEA sentences to the realtime mode, which writes a KML file of the last position.
func (c Client) LastPosition(ctx context.Context, input, output string, dry bool, consent Consent) (Place, error) {
	var res Place
	program, err := c.ready(ctx)
	if err != nil {
		return res, err
	}
	if err := checkInput("input", input); err != nil {
		return res, err
	}
	if info, err := os.Stat(input); err != nil || info.Size() > maxLog {
		return res, usage("input", "the log is larger than 1 MB. Cut it to its last part")
	}
	t := newTarget(output, consent, dry)
	w, err := newWork()
	if err != nil {
		return res, err
	}
	defer w.close()
	in, err := c.read(ctx, w, Request{Inputs: []string{input}, From: "nmea"}, 0)
	if err != nil {
		return res, err
	}
	exit, err := c.feed(ctx, w, program, input, "-T", "-i", "nmea", "-f", "-", "-o", "kml", "-F", w.path("last.kml"))
	if err != nil {
		return res, err
	}
	// The end of the log ends realtime mode with exit 1. Only the file tells whether it worked.
	data, readErr := os.ReadFile(w.path("last.kml"))
	if exit > 1 || readErr != nil {
		return res, failed(fmt.Errorf("gpsbabel ended with exit %d: %w", exit, w.detail()))
	}
	if res.Point, err = lastPlace(data); err != nil {
		return res, err
	}
	res.Points = in.counts.Total()
	return res, res.save(t, []file{{w.path("last.kml"), output}}, []string{input})
}

// lastPlace reads the first placemark, which realtime mode keeps for the last position.
func lastPlace(data []byte) (Point, error) {
	p := Point{Kind: "waypoint"}
	bad := failed(errors.New("gpsbabel wrote an unknown KML file"))
	if !bytes.HasSuffix(bytes.TrimSpace(data), []byte("</kml>")) {
		return p, bad
	}
	_, after, _ := strings.Cut(string(data), "<coordinates>")
	text, _, found := strings.Cut(after, "</coordinates>")
	parts := strings.Split(text, ",")
	if !found || len(parts) < 2 {
		return p, bad
	}
	lon, lonErr := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	lat, latErr := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if lonErr != nil || latErr != nil ||
		math.IsNaN(lat) || math.IsInf(lat, 0) || lat < -90 || lat > 90 ||
		math.IsNaN(lon) || math.IsInf(lon, 0) || lon < -180 || lon > 180 {
		return p, bad
	}
	p.Latitude, p.Longitude = lat, lon
	return p, nil
}
