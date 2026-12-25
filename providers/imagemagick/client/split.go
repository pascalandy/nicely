package client

import (
	"path/filepath"
	"strconv"
	"strings"
)

// channelNames holds the names of the results by the number of channels that magick separates.
var channelNames = map[int][]string{
	1: {"gray"}, 2: {"gray", "alpha"}, 3: {"red", "green", "blue"}, 4: {"red", "green", "blue", "alpha"},
}

// split saves each frame, or each channel, as its own file.
func split(r Request) (job, error) {
	by, dir, format := r.Flags["by"], r.Flags["output-dir"], r.Flags["format"]
	input := r.Inputs[0]
	switch {
	case !oneOf("frames", "channels")(by):
		return job{}, invalid("by", "unknown part")
	case dir == "":
		return job{}, invalid("folder", "--output-dir is missing")
	}
	name := inFolder("", filepath.Base(input), format)[1:]
	if _, err := outputFormat(name); err != nil {
		return job{}, err
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	var whole string
	return job{
		read: r.Inputs,
		expand: func(s *session) ([]File, error) {
			p, err := s.load(input)
			if err != nil {
				return nil, err
			}
			parts := make([]string, len(p.frames))
			for i := range parts {
				parts[i] = strconv.Itoa(i)
			}
			whole = p.arg
			if by == "channels" {
				if err := p.single(); err != nil {
					return nil, err
				}
				separate := s.path(".miff")
				if _, err := s.magick(p.arg, "-separate", "MIFF:"+separate); err != nil {
					return nil, err
				}
				all, err := s.probe("MIFF", separate)
				if err != nil {
					return nil, err
				}
				if parts = channelNames[len(all.frames)]; parts == nil {
					return nil, drift("channels")
				}
				whole = all.arg
			}
			files := make([]File, len(parts))
			for i, part := range parts {
				if files[i], err = target(inFolder(dir, stem+"-"+part+ext, ""), nil); err != nil {
					return nil, err
				}
			}
			return files, nil
		},
		draw: func(s *session, files []File) error {
			// magick puts the number of each frame in place of %d.
			base := s.path("")
			for i := range files {
				files[i].ref = base + "-" + strconv.Itoa(i) + ".miff"
			}
			_, err := s.magick(whole, "-scene", "0", "+adjoin", "MIFF:"+base+"-%d.miff")
			return err
		},
	}, nil
}
