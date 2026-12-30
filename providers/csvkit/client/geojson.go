package client

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"math"
	"os"
	"strconv"
	"unicode/utf8"
)

func verifyGeoJSON(path string) error {
	data, err := os.ReadFile(path)
	if err != nil || !utf8.Valid(data) {
		return fs.ErrInvalid
	}
	body := bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var root any
	if err := dec.Decode(&root); err != nil {
		return fs.ErrInvalid
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return fs.ErrInvalid
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return fs.ErrInvalid
	}
	if kind, ok := obj["type"].(string); !ok || kind != "FeatureCollection" {
		return fs.ErrInvalid
	}
	features, ok := obj["features"].([]any)
	if !ok {
		return fs.ErrInvalid
	}
	for _, item := range features {
		if !validGeoFeature(item) {
			return fs.ErrInvalid
		}
	}
	return nil
}

func validGeoFeature(v any) bool {
	feat, ok := v.(map[string]any)
	if !ok {
		return false
	}
	if kind, hasType := feat["type"]; hasType {
		if s, ok := kind.(string); !ok || s != "Feature" {
			return false
		}
	}
	// csvkit.convert.geojs calls feature.get('properties', {}).keys(), so explicit null fails.
	if props, hasProps := feat["properties"]; hasProps {
		if _, ok := props.(map[string]any); !ok {
			return false
		}
	}
	geom, hasGeom := feat["geometry"]
	if !hasGeom {
		return false
	}
	if geom == nil {
		return true
	}
	return validGeometry(geom, 0)
}

func validGeometry(v any, depth int) bool {
	if depth > 16 {
		return false
	}
	geom, ok := v.(map[string]any)
	if !ok {
		return false
	}
	kind, ok := geom["type"].(string)
	if !ok {
		return false
	}
	switch kind {
	case "Point":
		return validPosition(geom["coordinates"])
	case "MultiPoint":
		return validPositionList(geom["coordinates"], 0)
	case "LineString":
		return validPositionList(geom["coordinates"], 2)
	case "MultiLineString":
		return validNestedPositions(geom["coordinates"], 2)
	case "Polygon":
		return validNestedPositions(geom["coordinates"], 4)
	case "MultiPolygon":
		polys, ok := geom["coordinates"].([]any)
		if !ok {
			return false
		}
		for _, poly := range polys {
			if !validNestedPositions(poly, 4) {
				return false
			}
		}
		return true
	case "GeometryCollection":
		geoms, ok := geom["geometries"].([]any)
		if !ok {
			return false
		}
		for _, child := range geoms {
			if !validGeometry(child, depth+1) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func validPosition(v any) bool {
	coords, ok := v.([]any)
	if !ok || len(coords) < 2 {
		return false
	}
	for _, c := range coords {
		num, ok := c.(json.Number)
		if !ok {
			return false
		}
		f, err := strconv.ParseFloat(string(num), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return false
		}
	}
	return true
}

func validPositionList(v any, minLen int) bool {
	items, ok := v.([]any)
	if !ok || len(items) < minLen {
		return false
	}
	for _, item := range items {
		if !validPosition(item) {
			return false
		}
	}
	return true
}

func validNestedPositions(v any, minLen int) bool {
	lists, ok := v.([]any)
	if !ok {
		return false
	}
	for _, list := range lists {
		if !validPositionList(list, minLen) {
			return false
		}
	}
	return true
}
