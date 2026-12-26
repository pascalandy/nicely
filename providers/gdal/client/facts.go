package client

import (
	"encoding/json"
)

type rasterInfo struct {
	Driver       string                     `json:"driverShortName"`
	Size         []int                      `json:"size"`
	GeoTransform []float64                  `json:"geoTransform"`
	Metadata     map[string]json.RawMessage `json:"metadata"`
	GCPs         struct {
		List []any `json:"gcpList"`
	} `json:"gcps"`
	Bands []struct {
		Type       string           `json:"type"`
		Checksum   *int64           `json:"checksum"`
		Min        *float64         `json:"computedMin"`
		Max        *float64         `json:"computedMax"`
		Mean       *float64         `json:"mean"`
		StdDev     *float64         `json:"stdDev"`
		NoData     any              `json:"noDataValue"`
		Scale      *float64         `json:"scale"`
		Color      string           `json:"colorInterpretation"`
		ColorTable *json.RawMessage `json:"colorTable"`
		Overviews  []struct {
			Checksum *int64 `json:"checksum"`
		} `json:"overviews"`
	} `json:"bands"`
	STAC struct {
		EPSG *int `json:"proj:epsg"`
	} `json:"stac"`
}

var bits = map[string]int{
	"Byte": 8, "UInt8": 8, "Int8": 8, "UInt16": 16, "Int16": 16, "Float16": 16, "UInt32": 32, "Int32": 32, "Float32": 32, "UInt64": 64, "Int64": 64, "Float64": 64,
	"CInt16": 32, "CInt32": 64, "CFloat32": 64, "CFloat64": 128,
}

// raster reads every pixel of a dataset, because a checksum needs them all. all adds the whole answer of gdal.
func (s *session) raster(path string, all bool, options ...string) (Facts, error) {
	args := append([]string{"raster", "info", "--checksum", "--stats", "--min-max", "--output-format=json", "--input=" + path}, options...)
	raw, err := s.gdal(args...)
	if err != nil {
		return nil, err
	}
	var in rasterInfo
	if json.Unmarshal(raw, &in) != nil || len(in.Size) != 2 || len(in.Bands) == 0 || in.Bands[0].Checksum == nil {
		return nil, drift("raster info")
	}
	sums, types := make([]int64, len(in.Bands)), make([]string, len(in.Bands))
	for i, b := range in.Bands {
		if b.Checksum == nil {
			return nil, drift("raster info without a checksum")
		}
		sums[i], types[i] = *b.Checksum, b.Type
	}
	first := in.Bands[0]
	items := map[string]any{}
	if domain, ok := in.Metadata[""]; ok {
		_ = json.Unmarshal(domain, &items)
	}
	facts := Facts{
		"format": in.Driver, "width": in.Size[0], "height": in.Size[1], "bands": len(in.Bands), "types": types, "bits": bits[first.Type], "checksum": sums[0], "checksums": sums,
		"georeferenced": len(in.GeoTransform) == 6, "overviews": len(first.Overviews), "gcps": len(in.GCPs.List), "metadata_items": len(items),
		"has_nodata": first.NoData != nil, "has_palette": first.ColorTable != nil, "has_alpha": in.Bands[len(in.Bands)-1].Color == "Alpha",
	}
	for name, v := range map[string]*float64{"min": first.Min, "max": first.Max, "mean": first.Mean, "stddev": first.StdDev, "scale": first.Scale} {
		if v != nil {
			facts[name] = *v
		}
	}
	if v, ok := first.NoData.(float64); ok {
		facts["nodata"] = v
	}
	if len(in.GeoTransform) == 6 {
		facts["origin_x"], facts["origin_y"] = in.GeoTransform[0], in.GeoTransform[3]
		facts["pixel_width"], facts["pixel_height"] = in.GeoTransform[1], in.GeoTransform[5]
	}
	if len(first.Overviews) > 0 && first.Overviews[0].Checksum != nil {
		facts["overview_checksum"] = *first.Overviews[0].Checksum
	}
	if in.STAC.EPSG != nil {
		facts["epsg"] = *in.STAC.EPSG
	}
	if all {
		var info map[string]any
		if err := json.Unmarshal(raw, &info); err != nil {
			return nil, drift("raster info")
		}
		// stac repeats the other keys in another form.
		delete(info, "stac")
		facts["info"] = info
	}
	return facts, nil
}
