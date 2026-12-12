package phase9

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"dbquickbrowser/internal/model"
)

// Geo parsing (Phase 9): WKT (as returned by PostGIS ST_AsText) and
// GeoJSON text into flat ring lists the frontend can draw as SVG
// offline. Only X/Y are kept; Z/M ordinates are parsed and dropped.

// ParseGeometry parses WKT or GeoJSON text into a GeoGeometry.
func ParseGeometry(text string) (model.GeoGeometry, error) {
	s := strings.TrimSpace(text)
	if s == "" {
		return model.GeoGeometry{}, fmt.Errorf("empty geometry")
	}
	if strings.HasPrefix(s, "{") {
		return parseGeoJSON(s)
	}
	// EWKT: SRID=4326;POINT(...)
	if i := strings.Index(s, ";"); i >= 0 && strings.HasPrefix(strings.ToUpper(s), "SRID=") {
		s = strings.TrimSpace(s[i+1:])
	}
	p := &wktParser{toks: wktTokens(s)}
	geom, err := p.parseGeometry()
	if err != nil {
		return model.GeoGeometry{}, err
	}
	if p.i != len(p.toks) {
		return model.GeoGeometry{}, fmt.Errorf("trailing data after geometry")
	}
	return geom, nil
}

func wktTokens(s string) []string {
	var toks []string
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			i++
		case c == '(' || c == ')' || c == ',':
			toks = append(toks, string(c))
			i++
		default:
			j := i
			for j < len(s) && !strings.ContainsRune(" \t\r\n(),", rune(s[j])) {
				j++
			}
			toks = append(toks, s[i:j])
			i = j
		}
	}
	return toks
}

type wktParser struct {
	toks []string
	i    int
}

func (p *wktParser) peek() string {
	if p.i < len(p.toks) {
		return p.toks[p.i]
	}
	return ""
}

func (p *wktParser) next() string {
	t := p.peek()
	p.i++
	return t
}

func (p *wktParser) expect(tok string) error {
	if got := p.next(); got != tok {
		return fmt.Errorf("expected %q, got %q", tok, got)
	}
	return nil
}

// parsePoint reads one coordinate tuple (2+ ordinates, keeps X/Y).
func (p *wktParser) parsePoint() (model.GeoPoint, error) {
	var nums []float64
	for {
		t := p.peek()
		if t == "" || t == "," || t == ")" || t == "(" {
			break
		}
		v, err := strconv.ParseFloat(p.next(), 64)
		if err != nil {
			return model.GeoPoint{}, fmt.Errorf("bad coordinate %q", t)
		}
		nums = append(nums, v)
	}
	if len(nums) < 2 {
		return model.GeoPoint{}, fmt.Errorf("coordinate needs at least 2 ordinates")
	}
	return model.GeoPoint{X: nums[0], Y: nums[1]}, nil
}

// parseRing reads "(x y, x y, ...)".
func (p *wktParser) parseRing() ([]model.GeoPoint, error) {
	if err := p.expect("("); err != nil {
		return nil, err
	}
	var pts []model.GeoPoint
	for {
		pt, err := p.parsePoint()
		if err != nil {
			return nil, err
		}
		pts = append(pts, pt)
		switch p.next() {
		case ",":
			continue
		case ")":
			return pts, nil
		default:
			return nil, fmt.Errorf("expected , or ) in coordinate list")
		}
	}
}

// parseRingList reads "((...), (...))" (polygon rings / multi parts).
func (p *wktParser) parseRingList() ([][]model.GeoPoint, error) {
	if err := p.expect("("); err != nil {
		return nil, err
	}
	var rings [][]model.GeoPoint
	for {
		ring, err := p.parseRing()
		if err != nil {
			return nil, err
		}
		rings = append(rings, ring)
		switch p.next() {
		case ",":
			continue
		case ")":
			return rings, nil
		default:
			return nil, fmt.Errorf("expected , or ) in ring list")
		}
	}
}

func (p *wktParser) parseGeometry() (model.GeoGeometry, error) {
	name := strings.ToUpper(p.next())
	// Dimension markers: POINT Z, POINT M, POINT ZM (also glued: POINTZ).
	for _, suffix := range []string{"ZM", "Z", "M"} {
		if strings.HasSuffix(name, suffix) && len(name) > len(suffix) {
			name = strings.TrimSuffix(name, suffix)
			break
		}
	}
	if d := strings.ToUpper(p.peek()); d == "Z" || d == "M" || d == "ZM" {
		p.next()
	}
	if strings.EqualFold(p.peek(), "EMPTY") {
		p.next()
		return model.GeoGeometry{Type: titleGeom(name), Rings: [][]model.GeoPoint{}, Parts: 0}, nil
	}
	switch name {
	case "POINT":
		ring, err := p.parseRing()
		if err != nil {
			return model.GeoGeometry{}, err
		}
		if len(ring) != 1 {
			return model.GeoGeometry{}, fmt.Errorf("POINT needs exactly one coordinate")
		}
		return model.GeoGeometry{Type: "Point", Rings: [][]model.GeoPoint{ring}, Parts: 1}, nil
	case "LINESTRING", "LINEARRING":
		ring, err := p.parseRing()
		if err != nil {
			return model.GeoGeometry{}, err
		}
		return model.GeoGeometry{Type: "LineString", Rings: [][]model.GeoPoint{ring}, Parts: 1}, nil
	case "POLYGON":
		rings, err := p.parseRingList()
		if err != nil {
			return model.GeoGeometry{}, err
		}
		return model.GeoGeometry{Type: "Polygon", Rings: rings, Parts: 1}, nil
	case "MULTIPOINT":
		// Both MULTIPOINT(1 2, 3 4) and MULTIPOINT((1 2), (3 4)).
		if err := p.expect("("); err != nil {
			return model.GeoGeometry{}, err
		}
		var rings [][]model.GeoPoint
		for {
			if p.peek() == "(" {
				ring, err := p.parseRing()
				if err != nil {
					return model.GeoGeometry{}, err
				}
				rings = append(rings, ring)
			} else {
				pt, err := p.parsePoint()
				if err != nil {
					return model.GeoGeometry{}, err
				}
				rings = append(rings, []model.GeoPoint{pt})
			}
			switch p.next() {
			case ",":
				continue
			case ")":
				return model.GeoGeometry{Type: "MultiPoint", Rings: rings, Parts: len(rings)}, nil
			default:
				return model.GeoGeometry{}, fmt.Errorf("expected , or ) in MULTIPOINT")
			}
		}
	case "MULTILINESTRING":
		rings, err := p.parseRingList()
		if err != nil {
			return model.GeoGeometry{}, err
		}
		return model.GeoGeometry{Type: "MultiLineString", Rings: rings, Parts: len(rings)}, nil
	case "MULTIPOLYGON":
		if err := p.expect("("); err != nil {
			return model.GeoGeometry{}, err
		}
		var rings [][]model.GeoPoint
		parts := 0
		for {
			poly, err := p.parseRingList()
			if err != nil {
				return model.GeoGeometry{}, err
			}
			rings = append(rings, poly...)
			parts++
			switch p.next() {
			case ",":
				continue
			case ")":
				return model.GeoGeometry{Type: "MultiPolygon", Rings: rings, Parts: parts}, nil
			default:
				return model.GeoGeometry{}, fmt.Errorf("expected , or ) in MULTIPOLYGON")
			}
		}
	case "GEOMETRYCOLLECTION":
		if err := p.expect("("); err != nil {
			return model.GeoGeometry{}, err
		}
		var rings [][]model.GeoPoint
		parts := 0
		for {
			sub, err := p.parseGeometry()
			if err != nil {
				return model.GeoGeometry{}, err
			}
			rings = append(rings, sub.Rings...)
			parts++
			switch p.next() {
			case ",":
				continue
			case ")":
				return model.GeoGeometry{Type: "GeometryCollection", Rings: rings, Parts: parts}, nil
			default:
				return model.GeoGeometry{}, fmt.Errorf("expected , or ) in GEOMETRYCOLLECTION")
			}
		}
	default:
		return model.GeoGeometry{}, fmt.Errorf("unsupported geometry type %q", name)
	}
}

func titleGeom(name string) string {
	switch name {
	case "POINT":
		return "Point"
	case "LINESTRING", "LINEARRING":
		return "LineString"
	case "POLYGON":
		return "Polygon"
	case "MULTIPOINT":
		return "MultiPoint"
	case "MULTILINESTRING":
		return "MultiLineString"
	case "MULTIPOLYGON":
		return "MultiPolygon"
	case "GEOMETRYCOLLECTION":
		return "GeometryCollection"
	}
	return name
}

// --- GeoJSON ---

type geoJSON struct {
	Type        string          `json:"type"`
	Coordinates json.RawMessage `json:"coordinates"`
	Geometries  []geoJSON       `json:"geometries"`
	Geometry    *geoJSON        `json:"geometry"`
	Features    []geoJSON       `json:"features"`
}

func parseGeoJSON(s string) (model.GeoGeometry, error) {
	var g geoJSON
	if err := json.Unmarshal([]byte(s), &g); err != nil {
		return model.GeoGeometry{}, fmt.Errorf("invalid GeoJSON: %w", err)
	}
	return geoJSONGeometry(g)
}

func geoJSONGeometry(g geoJSON) (model.GeoGeometry, error) {
	switch g.Type {
	case "Feature":
		if g.Geometry == nil {
			return model.GeoGeometry{}, fmt.Errorf("GeoJSON Feature has no geometry")
		}
		return geoJSONGeometry(*g.Geometry)
	case "FeatureCollection":
		var rings [][]model.GeoPoint
		parts := 0
		for _, f := range g.Features {
			sub, err := geoJSONGeometry(f)
			if err != nil {
				return model.GeoGeometry{}, err
			}
			rings = append(rings, sub.Rings...)
			parts++
		}
		return model.GeoGeometry{Type: "GeometryCollection", Rings: rings, Parts: parts}, nil
	case "GeometryCollection":
		var rings [][]model.GeoPoint
		for _, sub := range g.Geometries {
			geom, err := geoJSONGeometry(sub)
			if err != nil {
				return model.GeoGeometry{}, err
			}
			rings = append(rings, geom.Rings...)
		}
		return model.GeoGeometry{Type: "GeometryCollection", Rings: rings, Parts: len(g.Geometries)}, nil
	case "Point":
		var c []float64
		if err := json.Unmarshal(g.Coordinates, &c); err != nil || len(c) < 2 {
			return model.GeoGeometry{}, fmt.Errorf("bad GeoJSON Point coordinates")
		}
		return model.GeoGeometry{Type: "Point",
			Rings: [][]model.GeoPoint{{{X: c[0], Y: c[1]}}}, Parts: 1}, nil
	case "MultiPoint", "LineString":
		ring, err := geoJSONRing(g.Coordinates)
		if err != nil {
			return model.GeoGeometry{}, err
		}
		if g.Type == "MultiPoint" {
			rings := make([][]model.GeoPoint, len(ring))
			for i, pt := range ring {
				rings[i] = []model.GeoPoint{pt}
			}
			return model.GeoGeometry{Type: "MultiPoint", Rings: rings, Parts: len(rings)}, nil
		}
		return model.GeoGeometry{Type: "LineString", Rings: [][]model.GeoPoint{ring}, Parts: 1}, nil
	case "Polygon", "MultiLineString":
		rings, err := geoJSONRings(g.Coordinates)
		if err != nil {
			return model.GeoGeometry{}, err
		}
		parts := 1
		if g.Type == "MultiLineString" {
			parts = len(rings)
		}
		return model.GeoGeometry{Type: g.Type, Rings: rings, Parts: parts}, nil
	case "MultiPolygon":
		var polys [][][][]float64
		if err := json.Unmarshal(g.Coordinates, &polys); err != nil {
			return model.GeoGeometry{}, fmt.Errorf("bad GeoJSON MultiPolygon coordinates")
		}
		var rings [][]model.GeoPoint
		for _, poly := range polys {
			for _, ring := range poly {
				rings = append(rings, coordsToRing(ring))
			}
		}
		return model.GeoGeometry{Type: "MultiPolygon", Rings: rings, Parts: len(polys)}, nil
	default:
		return model.GeoGeometry{}, fmt.Errorf("unsupported GeoJSON type %q", g.Type)
	}
}

func coordsToRing(coords [][]float64) []model.GeoPoint {
	ring := make([]model.GeoPoint, 0, len(coords))
	for _, c := range coords {
		if len(c) >= 2 {
			ring = append(ring, model.GeoPoint{X: c[0], Y: c[1]})
		}
	}
	return ring
}

func geoJSONRing(raw json.RawMessage) ([]model.GeoPoint, error) {
	var coords [][]float64
	if err := json.Unmarshal(raw, &coords); err != nil {
		return nil, fmt.Errorf("bad GeoJSON coordinates")
	}
	return coordsToRing(coords), nil
}

func geoJSONRings(raw json.RawMessage) ([][]model.GeoPoint, error) {
	var coords [][][]float64
	if err := json.Unmarshal(raw, &coords); err != nil {
		return nil, fmt.Errorf("bad GeoJSON coordinates")
	}
	rings := make([][]model.GeoPoint, len(coords))
	for i, ring := range coords {
		rings[i] = coordsToRing(ring)
	}
	return rings, nil
}

// GeometryBBox computes the bounding box over geometries; ok is false
// when there are no points at all.
func GeometryBBox(geoms []model.GeoGeometry) (model.GeoBBox, bool) {
	var bb model.GeoBBox
	found := false
	for _, g := range geoms {
		for _, ring := range g.Rings {
			for _, pt := range ring {
				if !found {
					bb = model.GeoBBox{MinX: pt.X, MinY: pt.Y, MaxX: pt.X, MaxY: pt.Y}
					found = true
					continue
				}
				bb.MinX = min(bb.MinX, pt.X)
				bb.MinY = min(bb.MinY, pt.Y)
				bb.MaxX = max(bb.MaxX, pt.X)
				bb.MaxY = max(bb.MaxY, pt.Y)
			}
		}
	}
	return bb, found
}
