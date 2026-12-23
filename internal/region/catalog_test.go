package region

import (
	"encoding/json"
	"testing"
)

func TestEmbeddedCatalog(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Version() != 1 || len(c.Regions()) != 230 {
		t.Fatalf("unexpected catalog version/count %d/%d", c.Version(), len(c.Regions()))
	}
	for _, r := range c.Regions() {
		if r.Code == "US" && r.Name == "United States" {
			return
		}
	}
	t.Fatal("US missing")
}
func TestKnownPoints(t *testing.T) {
	c, e := Load()
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range []struct {
		lat, lon float64
		code     string
	}{{39.7392, -104.9903, "US"}, {51.5074, -.1278, "GB"}, {-33.8688, 151.2093, "AU"}, {0, 179.9, ""}} {
		got, e := c.Resolve(v.lat, v.lon)
		if v.code == "" {
			if e != ErrNotResolved {
				t.Fatalf("(%v,%v)=%q,%v", v.lat, v.lon, got, e)
			}
		} else if e != nil || got != v.code {
			t.Fatalf("(%v,%v)=%q,%v want %s", v.lat, v.lon, got, e, v.code)
		}
	}
}
func TestGeometrySemantics(t *testing.T) {
	square := [][]float64{{0, 0}, {10, 0}, {10, 10}, {0, 10}, {0, 0}}
	hole := [][]float64{{3, 3}, {7, 3}, {7, 7}, {3, 7}, {3, 3}}
	catFrom := func(fs []feature) *Catalog {
		return &Catalog{version: 1, regions: []Region{{Code: "AA", Name: "A"}}, features: fs}
	}
	code := "AA"
	c := catFrom([]feature{{Code: &code, Geometry: [][][][]float64{{square, hole}}, bounds: box{0, 0, 10, 10}}})
	if _, e := c.Resolve(5, 5); e != ErrNotResolved {
		t.Fatalf("hole=%v", e)
	}
	if got, e := c.Resolve(5, 1); e != nil || got != "AA" {
		t.Fatalf("exterior=%q,%v", got, e)
	}
	if _, e := c.Resolve(5, 0); e != ErrAmbiguous { // same single polygon boundary is not ambiguous unless two regions
		if e != nil {
			t.Fatalf("single boundary=%v", e)
		}
	}
	other := "BB"
	fs := []feature{{Code: &code, Geometry: [][][][]float64{{square}}, bounds: box{0, 0, 10, 10}}, {Code: &other, Geometry: [][][][]float64{{square}}, bounds: box{0, 0, 10, 10}}}
	if _, e := catFrom(fs).Resolve(5, 5); e != ErrAmbiguous {
		t.Fatalf("overlap=%v", e)
	}
}
func TestAntimeridian(t *testing.T) {
	inside, e := ringContains([][]float64{{179, -1}, {-179, -1}, {-179, 1}, {179, 1}, {179, -1}}, -179.5, 0)
	if e || !inside {
		t.Fatal("western dateline point not contained")
	}
	inside, e = ringContains([][]float64{{179, -1}, {-179, -1}, {-179, 1}, {179, 1}, {179, -1}}, 179.5, 0)
	if e || !inside {
		t.Fatal("eastern dateline point not contained")
	}
}
func TestGeneratedCatalogIsJSON(t *testing.T) {
	var v any
	if e := json.Unmarshal(catalogJSON, &v); e != nil {
		t.Fatal(e)
	}
}

func TestHasFindsEveryCatalogCode(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range c.Regions() {
		if !c.Has(r.Code) {
			t.Fatalf("Has(%q) = false", r.Code)
		}
	}
	for _, code := range []string{"", "af", "XX"} {
		if c.Has(code) {
			t.Fatalf("Has(%q) = true", code)
		}
	}
}

func TestHoleBoundaryIsExcluded(t *testing.T) {
	square := [][]float64{{0, 0}, {10, 0}, {10, 10}, {0, 10}, {0, 0}}
	hole := [][]float64{{3, 3}, {7, 3}, {7, 7}, {3, 7}, {3, 3}}
	if polygonCollectionContains([][][][]float64{{square, hole}}, 5, 3) {
		t.Fatal("point on hole boundary counted as exterior polygon")
	}
}

func TestAdjacentPolygonsOnSharedBoundaryAreAmbiguous(t *testing.T) {
	left := [][]float64{{0, 0}, {5, 0}, {5, 10}, {0, 10}, {0, 0}}
	right := [][]float64{{5, 0}, {10, 0}, {10, 10}, {5, 10}, {5, 0}}
	aa, bb := "AA", "BB"
	c := &Catalog{features: []feature{
		{Code: &aa, Geometry: [][][][]float64{{left}}, bounds: box{0, 0, 5, 10}},
		{Code: &bb, Geometry: [][][][]float64{{right}}, bounds: box{5, 0, 10, 10}},
	}}
	if _, err := c.Resolve(5, 5); err != ErrAmbiguous {
		t.Fatalf("shared boundary = %v, want ErrAmbiguous", err)
	}
}
