package client

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
)

// Point is one point of the data.
type Point struct {
	Kind      string   `json:"kind"`
	Name      string   `json:"name"`
	Latitude  float64  `json:"latitude"`
	Longitude float64  `json:"longitude"`
	Altitude  *float64 `json:"altitude"`
	Time      string   `json:"time"`
}

// Counts says what a private GPX copy holds.
type Counts struct {
	Waypoints, Routes, RoutePoints, Tracks, TrackPoints int
	// Altitudes counts the points with an altitude other than 0, because some formats give 0 for none.
	Altitudes, Times int
	// The bounds have a meaning only with a point.
	South, North, West, East float64
	Points                   []Point
}

// Total is the number of all points.
func (c Counts) Total() int { return c.Waypoints + c.RoutePoints + c.TrackPoints }

// flags selects the kinds of data that the counts show.
func (c Counts) flags() []string {
	var flags []string
	for _, kind := range []struct {
		flag string
		n    int
	}{{"-w", c.Waypoints}, {"-t", c.TrackPoints}, {"-r", c.RoutePoints}} {
		if kind.n > 0 {
			flags = append(flags, kind.flag)
		}
	}
	return flags
}

// element is a point of GPX.
type element struct {
	Lat  string `xml:"lat,attr"`
	Lon  string `xml:"lon,attr"`
	Ele  string `xml:"ele"`
	Time string `xml:"time"`
	Name string `xml:"name"`
}

// readGPX counts a GPX file that gpsbabel wrote, and keeps its first points. Any other shape is an error.
func readGPX(path string, keep int) (Counts, error) {
	c := Counts{Points: []Point{}}
	f, err := os.Open(path)
	if err != nil {
		return c, failed(err)
	}
	defer func() { _ = f.Close() }()
	decoder, root := xml.NewDecoder(f), false
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) && root {
			return c, nil
		}
		if err != nil {
			return c, failed(errors.Join(errors.New("gpsbabel wrote an invalid GPX copy"), err))
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "gpx":
			root = true
		case "rte":
			c.Routes++
		case "trk":
			c.Tracks++
		case "wpt", "rtept", "trkpt":
			var e element
			if err := decoder.DecodeElement(&e, &start); err != nil {
				return c, failed(err)
			}
			if err := c.add(start.Name.Local, e, keep); err != nil {
				return c, err
			}
		}
	}
}

func (c *Counts) add(tag string, e element, keep int) error {
	p := Point{Name: e.Name, Time: e.Time}
	lat, latErr := strconv.ParseFloat(e.Lat, 64)
	lon, lonErr := strconv.ParseFloat(e.Lon, 64)
	if err := errors.Join(latErr, lonErr); err != nil {
		return failed(err)
	}
	if math.IsNaN(lat) || math.IsInf(lat, 0) || lat < -90 || lat > 90 ||
		math.IsNaN(lon) || math.IsInf(lon, 0) || lon < -180 || lon > 180 {
		return failed(fmt.Errorf("gpsbabel wrote out-of-range coordinates (%v, %v)", lat, lon))
	}
	p.Latitude, p.Longitude = lat, lon
	if e.Ele != "" {
		ele, err := strconv.ParseFloat(e.Ele, 64)
		if err != nil {
			return failed(err)
		}
		if math.IsNaN(ele) || math.IsInf(ele, 0) {
			return failed(fmt.Errorf("gpsbabel wrote a non-finite altitude (%v)", ele))
		}
		p.Altitude = &ele
		if ele != 0 {
			c.Altitudes++
		}
	}
	if e.Time != "" {
		c.Times++
	}
	if c.Total() == 0 {
		c.South, c.North, c.West, c.East = lat, lat, lon, lon
	}
	c.South, c.North, c.West, c.East = min(c.South, lat), max(c.North, lat), min(c.West, lon), max(c.East, lon)
	switch tag {
	case "wpt":
		p.Kind = "waypoint"
		c.Waypoints++
	case "rtept":
		p.Kind = "route"
		c.RoutePoints++
	default:
		p.Kind = "track"
		c.TrackPoints++
	}
	if len(c.Points) < keep {
		c.Points = append(c.Points, p)
	}
	return nil
}
