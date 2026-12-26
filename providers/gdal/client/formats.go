package client

import (
	"path/filepath"
	"strings"
)

// kind says what a command writes.
type kind int

const (
	raster kind = iota + 1
	vector
	// either means that the extension of the output decides between raster and vector.
	either
	cube
	folder
	plain
)

// The formats that hold a whole dataset in one file. Any other extension is refused, because its result would lose a part or need several files.
var (
	rasterFormats = map[string]string{".tif": "GTiff", ".tiff": "GTiff", ".png": "PNG", ".jpg": "JPEG", ".jpeg": "JPEG", ".img": "HFA"}
	vectorFormats = map[string]string{
		".geojson": "GeoJSON", ".json": "GeoJSON", ".geojsonl": "GeoJSONSeq", ".gpkg": "GPKG", ".fgb": "FlatGeobuf", ".csv": "CSV", ".kml": "KML", ".sqlite": "SQLite",
	}
	cubeFormats = map[string]string{".zarr": "Zarr"}
)

func extension(path string) string { return strings.ToLower(filepath.Ext(path)) }

// format gives the driver and the exact kind of an output.
func (k kind) format(path string) (string, kind, error) {
	ext := extension(path)
	if name := rasterFormats[ext]; name != "" && (k == raster || k == either) {
		return name, raster, nil
	}
	if name := vectorFormats[ext]; name != "" && (k == vector || k == either) {
		return name, vector, nil
	}
	if name := cubeFormats[ext]; name != "" && k == cube {
		return name, cube, nil
	}
	if k == folder || k == plain {
		return "", k, nil
	}
	return "", k, invalid(map[kind]string{raster: "raster-format", vector: "vector-format", either: "any-format", cube: "cube-format"}[k], "the output %q has no usable extension", path)
}
