// Package region provides the embedded, offline country catalog and deterministic resolver.
package region

import (
	_ "embed"
	"encoding/json"
	"errors"
	"math"
)

//go:embed catalog.gen.json
var catalogJSON []byte

var (
	ErrNotResolved = errors.New("region not resolved")
	ErrAmbiguous   = errors.New("region ambiguous")
)

type Region struct {
	Code string `json:"code"`
	Name string `json:"name"`
}
type Point struct{ Longitude, Latitude float64 }
type feature struct {
	Code       *string         `json:"code"`
	ManualOnly bool            `json:"manual_only"`
	Geometry   [][][][]float64 `json:"geometry"`
	bounds     box
}
type box struct{ minX, minY, maxX, maxY float64 }
type rawCatalog struct {
	CatalogVersion int       `json:"catalog_version"`
	Regions        []Region  `json:"regions"`
	Features       []feature `json:"features"`
}

// Catalog is immutable after construction and safe for concurrent resolution.
type Catalog struct {
	version  int
	regions  []Region
	codes    map[string]struct{}
	features []feature
}

// Load returns the checked-in generated catalog, validating code/geometry invariants.
func Load() (*Catalog, error) {
	var raw rawCatalog
	if err := json.Unmarshal(catalogJSON, &raw); err != nil {
		return nil, err
	}
	if raw.CatalogVersion <= 0 || len(raw.Regions) == 0 || len(raw.Features) == 0 {
		return nil, errors.New("invalid generated region catalog")
	}
	codes := make(map[string]bool, len(raw.Regions))
	for i, r := range raw.Regions {
		if len(r.Code) != 2 || r.Name == "" || codes[r.Code] || (i > 0 && (raw.Regions[i-1].Name > r.Name)) {
			return nil, errors.New("invalid generated region list")
		}
		codes[r.Code] = true
	}
	for i := range raw.Features {
		f := &raw.Features[i]
		if !f.ManualOnly && (f.Code == nil || !codes[*f.Code]) {
			return nil, errors.New("feature has invalid code")
		}
		if f.ManualOnly && f.Code != nil {
			return nil, errors.New("manual feature has code")
		}
		f.bounds = geometryBounds(f.Geometry)
		if !validGeometry(f.Geometry) {
			return nil, errors.New("feature has invalid geometry")
		}
	}
	codeIndex := make(map[string]struct{}, len(codes))
	for code := range codes {
		codeIndex[code] = struct{}{}
	}
	return &Catalog{version: raw.CatalogVersion, regions: append([]Region(nil), raw.Regions...), codes: codeIndex, features: raw.Features}, nil
}
func (c *Catalog) Version() int      { return c.version }
func (c *Catalog) Regions() []Region { return append([]Region(nil), c.regions...) }
func (c *Catalog) Has(code string) bool {
	_, ok := c.codes[code]
	return ok
}

// Resolve returns exactly one mapped feature. Boundary and overlapping feature hits are ambiguous.
func (c *Catalog) Resolve(latitude, longitude float64) (string, error) {
	if math.IsNaN(latitude) || math.IsInf(latitude, 0) || latitude < -90 || latitude > 90 || math.IsNaN(longitude) || math.IsInf(longitude, 0) || longitude < -180 || longitude > 180 {
		return "", ErrNotResolved
	}
	matches := map[string]bool{}
	ambiguous := false
	for _, f := range c.features {
		if pBoundsContains(f.bounds, longitude, latitude) || crossesDateline(f.bounds) {
			if polygonCollectionContains(f.Geometry, longitude, latitude) {
				if f.ManualOnly || f.Code == nil {
					ambiguous = true
				} else {
					matches[*f.Code] = true
				}
			}
		}
	}
	if ambiguous || len(matches) > 1 {
		return "", ErrAmbiguous
	}
	for code := range matches {
		return code, nil
	}
	return "", ErrNotResolved
}
func polygonCollectionContains(g [][][][]float64, x, y float64) bool {
	for _, poly := range g {
		if len(poly) == 0 {
			continue
		}
		inside, boundary := ringContains(poly[0], x, y)
		if !inside && !boundary {
			continue
		}
		hit := inside || boundary
		for _, hole := range poly[1:] {
			hi, b := ringContains(hole, x, y)
			if b {
				return false
			}
			if hi {
				hit = false
				break
			}
		}
		if hit {
			return true
		}
	}
	return false
}

// ringContains uses longitude-unwrapped vertices per query so antimeridian rings retain ordinary ray parity.
func ringContains(ring [][]float64, x, y float64) (inside, boundary bool) {
	if len(ring) < 4 {
		return false, false
	}
	points := make([][2]float64, len(ring))
	ref := x
	for i, p := range ring {
		lon := p[0]
		for lon-ref > 180 {
			lon -= 360
		}
		for lon-ref < -180 {
			lon += 360
		}
		points[i] = [2]float64{lon, p[1]}
	}
	for i, j := 0, len(points)-1; i < len(points); j, i = i, i+1 {
		xi, yi := points[i][0], points[i][1]
		xj, yj := points[j][0], points[j][1]
		if pointOnSegment(x, y, xi, yi, xj, yj) {
			return true, true
		}
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			inside = !inside
		}
	}
	return inside, false
}
func pointOnSegment(x, y, ax, ay, bx, by float64) bool {
	cross := (x-ax)*(by-ay) - (y-ay)*(bx-ax)
	if math.Abs(cross) > 1e-9 {
		return false
	}
	return x >= math.Min(ax, bx)-1e-12 && x <= math.Max(ax, bx)+1e-12 && y >= math.Min(ay, by)-1e-12 && y <= math.Max(ay, by)+1e-12
}
func pBoundsContains(b box, x, y float64) bool {
	return x >= b.minX-1e-9 && x <= b.maxX+1e-9 && y >= b.minY-1e-9 && y <= b.maxY+1e-9
}
func crossesDateline(b box) bool { return b.maxX-b.minX > 180 }
func validGeometry(g [][][][]float64) bool {
	if len(g) == 0 {
		return false
	}
	for _, p := range g {
		if len(p) == 0 {
			return false
		}
		for _, r := range p {
			if len(r) < 4 || r[0][0] != r[len(r)-1][0] || r[0][1] != r[len(r)-1][1] {
				return false
			}
		}
	}
	return true
}
func geometryBounds(g [][][][]float64) box {
	b := box{minX: math.Inf(1), minY: math.Inf(1), maxX: math.Inf(-1), maxY: math.Inf(-1)}
	for _, p := range g {
		for _, r := range p {
			for _, v := range r {
				b.minX = math.Min(b.minX, v[0])
				b.maxX = math.Max(b.maxX, v[0])
				b.minY = math.Min(b.minY, v[1])
				b.maxY = math.Max(b.maxY, v[1])
			}
		}
	}
	return b
}
