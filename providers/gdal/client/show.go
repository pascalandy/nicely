package client

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// reads holds the commands that only read.
var reads = map[string]func(*session, Request, []string) (Facts, error){
	"driver cog validate":    validateCOG,
	"driver gpkg validate":   validateGPKG,
	"driver pdf list-layers": layersPDF,
	"dataset check": func(s *session, r Request, _ []string) (Facts, error) {
		if _, err := s.gdal("dataset", "check", "--input="+local(r.Args[0])); err != nil {
			return nil, err
		}
		return Facts{"readable": true}, nil
	},
	"drivers": func(s *session, _ Request, _ []string) (Facts, error) {
		raw, err := s.gdal("--drivers")
		if err != nil {
			return nil, err
		}
		var list []struct {
			Name         string   `json:"short_name"`
			Title        string   `json:"long_name"`
			Scopes       []string `json:"scopes"`
			Capabilities []string `json:"capabilities"`
			Extensions   []string `json:"file_extensions"`
		}
		if json.Unmarshal(raw, &list) != nil || len(list) == 0 {
			return nil, drift("drivers")
		}
		entries, writes := []Facts{}, 0
		for _, d := range list {
			// A plugin without its library has a name and no capability.
			if len(d.Capabilities) == 0 {
				continue
			}
			can := slices.Contains(d.Capabilities, "create") || slices.Contains(d.Capabilities, "create_copy")
			if can {
				writes++
			}
			entries = append(entries, Facts{"name": d.Name, "title": d.Title, "scopes": append([]string{}, d.Scopes...), "extensions": append([]string{}, d.Extensions...), "writes": can})
		}
		return Facts{"count": len(entries), "writable": writes, "drivers": entries}, nil
	},
	"dataset identify": func(s *session, r Request, _ []string) (Facts, error) {
		paths := make([]string, len(r.Args))
		for i, path := range r.Args {
			paths[i] = local(path)
		}
		list, err := s.identify(paths)
		if err != nil {
			return nil, err
		}
		known, files := 0, 0
		for _, d := range list {
			if d.Driver != "" {
				known++
			}
			files += len(d.Files)
		}
		return Facts{"count": len(list), "identified": known, "files": files, "datasets": list}, nil
	},
	"mdim info": func(s *session, r Request, args []string) (Facts, error) {
		return s.cube(local(r.Args[0]), false, args...)
	},
	"raster info": func(s *session, r Request, args []string) (Facts, error) {
		return s.raster(local(r.Args[0]), true, args...)
	},
	"vector info": func(s *session, r Request, args []string) (Facts, error) {
		return s.vector(local(r.Args[0]), r.on("features") || r.Flags["limit"] != "" || r.Flags["fid"] != "", args...)
	},
	"raster compare":    compare,
	"raster pixel-info": pixel,
	"vector export-schema": func(s *session, r Request, args []string) (Facts, error) {
		raw, err := s.gdal(append(args, "vector", "export-schema", "--input="+local(r.Args[0]))...)
		if err != nil {
			return nil, err
		}
		var schema struct {
			Layers []struct {
				Fields     []any `json:"fields"`
				Geometries []any `json:"geometryFields"`
			} `json:"layers"`
		}
		var whole any
		if json.Unmarshal(raw, &schema) != nil || json.Unmarshal(raw, &whole) != nil || schema.Layers == nil {
			return nil, drift("export-schema")
		}
		facts := Facts{"layers": len(schema.Layers), "schema": whole}
		fields := 0
		for _, l := range schema.Layers {
			fields += len(l.Fields)
		}
		facts["fields"] = fields
		return facts, nil
	},
	"vsi list": func(s *session, r Request, args []string) (Facts, error) {
		raw, err := s.gdal(append([]string{"vsi", "list", "--long-listing", "--output-format=json", "--filename=" + local(r.Args[0])}, args...)...)
		if err != nil {
			return nil, err
		}
		var list []struct {
			Name string `json:"name"`
			Type string `json:"type"`
			Size int64  `json:"size"`
		}
		if json.Unmarshal(raw, &list) != nil {
			return nil, drift("vsi list")
		}
		entries, folders, bytes := make([]Facts, len(list)), 0, int64(0)
		for i, e := range list {
			if e.Type == "directory" {
				folders++
			}
			bytes += e.Size
			entries[i] = Facts{"name": e.Name, "type": e.Type, "bytes": e.Size}
		}
		return Facts{"count": len(list), "folders": folders, "total_bytes": bytes, "entries": entries}, nil
	},
	"vsi sozip list": func(s *session, r Request, _ []string) (Facts, error) {
		list, err := s.members(local(r.Args[0]))
		if err != nil {
			return nil, err
		}
		return memberFacts(list), nil
	},
	"vsi sozip validate": func(s *session, r Request, _ []string) (Facts, error) {
		raw, err := s.gdal("vsi", "sozip", "validate", "--input="+local(r.Args[0]))
		if err != nil {
			return nil, err
		}
		// gdal checks the structure only, so the client reads each member against its CRC.
		if _, err := contents(r.Args[0]); err != nil {
			return nil, &DatasetError{"the archive has a damaged member: " + err.Error()}
		}
		text := string(raw)
		switch {
		case strings.Contains(text, "is a valid .zip file, but does not contain any SOZip-enabled files"):
			return Facts{"valid": true, "seek_optimized": false, "optimized_members": 0}, nil
		case validZip.MatchString(text):
			n, _ := strconv.Atoi(validZip.FindStringSubmatch(text)[1])
			return Facts{"valid": true, "seek_optimized": true, "optimized_members": n}, nil
		}
		return nil, drift("sozip validate")
	},
}

var validZip = regexp.MustCompile(`is a valid \.zip file, and contains (\d+) SOZip-enabled`)

// Read answers a question about local data without a write.
func (c Client) Read(ctx context.Context, call provider.Call, r Request) (Facts, []string, error) {
	folders := []string{"mdim info", "vector info", "vector export-schema", "dataset identify", "dataset check", "vsi list"}
	for _, path := range r.Args {
		if err := checkInput(path, slices.Contains(folders, r.Verb)); err != nil {
			return nil, nil, err
		}
	}
	r.declared = c.declare()
	args, _, err := r.options("features")
	if err != nil {
		return nil, nil, err
	}
	s, done, err := c.open(ctx, call)
	if err != nil {
		return nil, nil, err
	}
	defer done()
	for _, path := range r.Args {
		s.sidecar(path)
	}
	facts, err := reads[r.Verb](s, r, args)
	if err != nil {
		return nil, nil, s.judge(err, r.Verb, r.Args)
	}
	return facts, s.messages, nil
}
