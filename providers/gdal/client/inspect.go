package client

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Dataset is one path that gdal looked at. Driver is empty when no driver knows it.
type Dataset struct {
	Name         string   `json:"name"`
	Driver       string   `json:"driver"`
	Files        []string `json:"file_list"`
	CRS          bool     `json:"has_crs"`
	GeoTransform bool     `json:"has_geotransform"`
}

func (s *session) identify(paths []string) ([]Dataset, error) {
	args := []string{"dataset", "identify", "--detailed", "--report-failures", "--output-format=json"}
	for _, path := range paths {
		args = append(args, "--filename="+path)
	}
	raw, err := s.gdal(args...)
	if err != nil {
		return nil, err
	}
	var list []Dataset
	if json.Unmarshal(raw, &list) != nil || len(list) != len(paths) {
		return nil, drift("dataset identify")
	}
	for i := range list {
		if list[i].Files == nil {
			list[i].Files = []string{}
		}
	}
	return list, nil
}

// cube reads the groups, arrays, and dimensions of a multidimensional dataset. own means a private result, and then the statistics read every value.
// The statistics write pam.aux.xml into a Zarr folder, so they never run on a dataset of the caller.
func (s *session) cube(path string, own bool, options ...string) (Facts, error) {
	args := []string{"mdim", "info", "--input=" + path}
	if own {
		args = append(args, "--stats")
		defer func() { _ = os.Remove(filepath.Join(path, "pam.aux.xml")) }()
	}
	raw, err := s.gdal(append(args, options...)...)
	if err != nil {
		return nil, err
	}
	var info map[string]any
	if json.Unmarshal(raw, &info) != nil || info["type"] == nil {
		return nil, drift("mdim info")
	}
	c := struct{ arrays, values, dimensions int }{}
	total := 0.0
	var visit func(v any)
	visit = func(v any) {
		m, ok := v.(map[string]any)
		if !ok {
			return
		}
		if size, ok := m["dimension_size"].([]any); ok || m["datatype"] != nil {
			n := 1.0
			for _, d := range size {
				f, _ := d.(float64)
				n *= f
			}
			c.arrays, c.values = c.arrays+1, c.values+int(n)
			if st, ok := m["statistics"].(map[string]any); ok {
				mean, _ := st["mean"].(float64)
				valid, _ := st["valid_sample_count"].(float64)
				total += mean * valid
			}
			return
		}
		if d, ok := m["dimensions"].([]any); ok {
			c.dimensions += len(d)
		}
		for _, key := range []string{"arrays", "groups"} {
			if inner, ok := m[key].(map[string]any); ok {
				for _, item := range inner {
					visit(item)
				}
			}
		}
	}
	visit(info)
	facts := Facts{"arrays": c.arrays, "dimensions": c.dimensions, "values": c.values, "info": info}
	if own {
		facts["value_sum"] = round(total)
	}
	return facts, nil
}

// compare reads the exit of gdal as the number of differences. An error line still means that the comparison failed.
func compare(s *session, r Request, args []string) (Facts, error) {
	ended, err := s.exec(s.program(append([]string{"raster", "compare", "--reference=" + local(r.Args[0]), "--input=" + local(r.Args[1])}, args...)))
	if err != nil {
		return nil, err
	}
	if rep := read(ended.Stderr); len(rep.errors) > 0 {
		return nil, s.refusal(rep, ended.Exit)
	}
	list := []string{}
	for text := range strings.Lines(string(ended.Stdout)) {
		// The progress bar can share the first line.
		text = strings.TrimSpace(progress.ReplaceAllString(text, ""))
		if text != "" {
			list = append(list, text)
		}
	}
	if (ended.Exit == 0) != (len(list) == 0) {
		return nil, drift("raster compare")
	}
	facts := Facts{"identical": len(list) == 0, "differences": len(list), "details": list, "pixels_differing": 0}
	for _, text := range list {
		if m := differing.FindStringSubmatch(text); m != nil {
			n, _ := strconv.Atoi(m[1])
			facts["pixels_differing"] = facts["pixels_differing"].(int) + n
		}
	}
	return facts, nil
}

var (
	progress  = regexp.MustCompile(`^0\.\.\.[0-9.]*( - done\.)?`)
	differing = regexp.MustCompile(`pixels differing: (\d+)`)
)

func pixel(s *session, r Request, args []string) (Facts, error) {
	raw, err := s.gdal(append([]string{"raster", "pixel-info", "--output-format=GeoJSON", "--input=" + local(r.Args[0])}, args...)...)
	if err != nil {
		return nil, err
	}
	var answer struct {
		Features []struct {
			Properties struct {
				Column float64 `json:"column"`
				Line   float64 `json:"line"`
				Bands  []struct {
					Band     int `json:"band_number"`
					Raw      any `json:"raw_value"`
					Unscaled any `json:"unscaled_value"`
				} `json:"bands"`
			} `json:"properties"`
		} `json:"features"`
	}
	if json.Unmarshal(raw, &answer) != nil || len(answer.Features) != 1 {
		return nil, drift("pixel-info")
	}
	p := answer.Features[0].Properties
	values := []Facts{}
	facts := Facts{"column": p.Column, "line": p.Line, "has_value": false}
	for _, b := range p.Bands {
		if b.Raw == nil {
			continue
		}
		values = append(values, Facts{"band": b.Band, "value": b.Raw, "unscaled": b.Unscaled})
		if v, ok := b.Raw.(float64); ok && facts["value"] == nil {
			facts["value"] = v
		}
		facts["has_value"] = true
	}
	facts["values"] = values
	return facts, nil
}

// Member is one file of a zip archive. Chunk is zero for a file without a seek index.
type Member struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
	Chunk int64  `json:"chunk_bytes"`
}

var member = regexp.MustCompile(`^\s*(\d+)\s+\d{4}-\d\d-\d\d \d\d:\d\d:\d\d  (.{27})  (.*?)(\s{2,}.*)?$`)

func (s *session) members(path string) ([]Member, error) {
	raw, err := s.gdal("vsi", "sozip", "list", "--input="+path)
	if err != nil {
		return nil, err
	}
	_, body, ok := strings.Cut(string(raw), "--------------\n")
	if !ok {
		return nil, drift("sozip list")
	}
	list := []Member{}
	for text := range strings.Lines(body) {
		m := member.FindStringSubmatch(strings.TrimRight(text, "\n"))
		if m == nil {
			return nil, drift("sozip list")
		}
		e := Member{Name: strings.TrimSpace(m[3])}
		e.Bytes, _ = strconv.ParseInt(m[1], 10, 64)
		if chunk := chunkSize.FindStringSubmatch(m[2]); chunk != nil {
			e.Chunk, _ = strconv.ParseInt(chunk[1], 10, 64)
		}
		list = append(list, e)
	}
	return list, nil
}

var chunkSize = regexp.MustCompile(`(\d+) bytes`)

func memberFacts(list []Member) Facts {
	total, optimized := int64(0), 0
	for _, e := range list {
		total += e.Bytes
		if e.Chunk > 0 {
			optimized++
		}
	}
	return Facts{"members": len(list), "optimized_members": optimized, "content_bytes": total, "entries": list}
}
