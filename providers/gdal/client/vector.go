package client

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
)

type layerInfo struct {
	Name       string           `json:"name"`
	Metadata   map[string]any   `json:"metadata"`
	Fields     []map[string]any `json:"fields"`
	Geometries []struct {
		Type string `json:"type"`
		CRS  struct {
			ID struct {
				Code any `json:"code"`
			} `json:"id"`
			JSON struct {
				ID struct {
					Code any `json:"code"`
				} `json:"id"`
			} `json:"projjson"`
		} `json:"coordinateSystem"`
	} `json:"geometryFields"`
}

type geometry struct {
	Type        string          `json:"type"`
	Coordinates json.RawMessage `json:"coordinates"`
	Geometries  []geometry      `json:"geometries"`
}

// shapes adds up what the geometries of a dataset hold.
type shapes struct {
	features, vertices, empty, multi, solid int
	box                                     [4]float64
	first                                   []float64
	numbers                                 float64
}

func (c *shapes) add(raw json.RawMessage, keep *[]any) error {
	var f struct {
		Properties map[string]any `json:"properties"`
		Geometry   *geometry      `json:"geometry"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return err
	}
	c.features++
	for _, v := range f.Properties {
		if n, ok := v.(float64); ok {
			c.numbers += n
		}
	}
	if keep != nil {
		var whole any
		_ = json.Unmarshal(raw, &whole)
		*keep = append(*keep, whole)
	}
	before := c.vertices
	if f.Geometry != nil {
		if strings.HasPrefix(f.Geometry.Type, "Multi") || f.Geometry.Type == "GeometryCollection" {
			c.multi++
		}
		if err := c.geometry(*f.Geometry); err != nil {
			return err
		}
	}
	if c.vertices == before {
		c.empty++
	}
	return nil
}

func (c *shapes) geometry(g geometry) error {
	for _, part := range g.Geometries {
		if err := c.geometry(part); err != nil {
			return err
		}
	}
	if len(g.Coordinates) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(g.Coordinates, &v); err != nil {
		return err
	}
	c.walk(v)
	return nil
}

func (c *shapes) walk(v any) {
	list, _ := v.([]any)
	if len(list) == 0 {
		return
	}
	x, ok := list[0].(float64)
	if !ok {
		for _, item := range list {
			c.walk(item)
		}
		return
	}
	y, _ := list[min(1, len(list)-1)].(float64)
	if c.vertices == 0 {
		c.box, c.first = [4]float64{x, y, x, y}, []float64{x, y}
	}
	c.vertices++
	if len(list) > 2 {
		c.solid++
	}
	c.box = [4]float64{min(c.box[0], x), min(c.box[1], y), max(c.box[2], x), max(c.box[3], y)}
}

// round keeps nine decimals, which is under a millimetre in degrees.
func round(v float64) float64 { return math.Round(v*1e9) / 1e9 }

// vector reads every feature of a dataset. keep adds the features and the layers to the answer.
func (s *session) vector(path string, keep bool, options ...string) (Facts, error) {
	var c shapes
	var layers []layerInfo
	var kept []any
	collect := &kept
	if !keep {
		collect = nil
	}
	var top map[string]json.RawMessage
	args := append([]string{"vector", "info", "--features", "--output-format=json", "--input=" + path}, options...)
	err := s.stream(func(r io.Reader) error {
		var err error
		if top, layers, err = readLayers(r, func(raw json.RawMessage) error { return c.add(raw, collect) }); err != nil {
			return drift("vector info: " + err.Error())
		}
		return nil
	}, args...)
	if err != nil {
		return nil, err
	}
	fields, items, typed, names := 0, 0, 0, make([]string, len(layers))
	types := []string{}
	facts := Facts{}
	var own map[string]map[string]any
	_ = json.Unmarshal(top["metadata"], &own)
	items += len(own[""])
	for i, l := range layers {
		names[i], fields = l.Name, fields+len(l.Fields)
		if m, ok := l.Metadata[""].(map[string]any); ok {
			items += len(m)
		}
		for _, g := range l.Geometries {
			types = append(types, g.Type)
			if !strings.HasPrefix(g.Type, "Unknown") && g.Type != "None" {
				typed++
			}
			for _, code := range []any{g.CRS.JSON.ID.Code, g.CRS.ID.Code} {
				if v, ok := code.(float64); ok && facts["epsg"] == nil {
					facts["epsg"] = int(v)
				}
			}
		}
	}
	var driver string
	_ = json.Unmarshal(top["driverShortName"], &driver)
	facts["format"], facts["layers"], facts["layer_names"], facts["fields"], facts["geometry_types"] = driver, len(layers), names, fields, types
	facts["features"], facts["vertices"], facts["empty_geometries"], facts["multi_geometries"] = c.features, c.vertices, c.empty, c.multi
	facts["vertices_with_z"], facts["metadata_items"], facts["number_sum"], facts["layers_with_one_type"] = c.solid, items, round(c.numbers), typed
	if c.vertices > 0 {
		facts["min_x"], facts["min_y"], facts["max_x"], facts["max_y"] = round(c.box[0]), round(c.box[1]), round(c.box[2]), round(c.box[3])
		facts["first_x"], facts["first_y"] = round(c.first[0]), round(c.first[1])
	}
	if keep {
		if kept == nil {
			kept = []any{}
		}
		facts["feature_list"] = kept
	}
	return facts, nil
}

// readLayers walks the answer one feature at a time, so a large dataset never fills the memory.
func readLayers(r io.Reader, feature func(json.RawMessage) error) (map[string]json.RawMessage, []layerInfo, error) {
	d := json.NewDecoder(r)
	top := map[string]json.RawMessage{}
	var layers []layerInfo
	err := object(d, func(key string) error {
		if key != "layers" {
			var v json.RawMessage
			err := d.Decode(&v)
			top[key] = v
			return err
		}
		return array(d, func() error {
			parts := map[string]json.RawMessage{}
			err := object(d, func(key string) error {
				if key == "features" {
					return array(d, func() error {
						var v json.RawMessage
						if err := d.Decode(&v); err != nil {
							return err
						}
						return feature(v)
					})
				}
				var v json.RawMessage
				err := d.Decode(&v)
				parts[key] = v
				return err
			})
			if err != nil {
				return err
			}
			raw, err := json.Marshal(parts)
			if err != nil {
				return err
			}
			var l layerInfo
			err = json.Unmarshal(raw, &l)
			layers = append(layers, l)
			return err
		})
	})
	if err == nil && layers == nil && top["layers"] == nil && top["driverShortName"] == nil {
		err = errors.New("no dataset")
	}
	return top, layers, err
}

func object(d *json.Decoder, each func(key string) error) error {
	return walk(d, '{', func() error {
		key, err := d.Token()
		if err != nil {
			return err
		}
		name, ok := key.(string)
		if !ok {
			return errors.New("a key is no text")
		}
		return each(name)
	})
}

func array(d *json.Decoder, each func() error) error { return walk(d, '[', each) }

func walk(d *json.Decoder, open json.Delim, each func() error) error {
	t, err := d.Token()
	if err != nil {
		return err
	}
	if t != open {
		return errors.New("expected " + strconv.Quote(open.String()))
	}
	for d.More() {
		if err := each(); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}
