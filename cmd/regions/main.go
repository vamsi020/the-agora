// Command regions deterministically projects the checked-in catalog source into server and mobile assets.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type region struct {
	Code     string   `json:"code"`
	Name     string   `json:"name"`
	Mappings []string `json:"natural_earth_mappings,omitempty"`
}
type manifest struct {
	CatalogVersion int      `json:"catalog_version"`
	Publishable    bool     `json:"publishable"`
	SourceState    string   `json:"source_state"`
	Regions        []region `json:"regions"`
}
type feature struct {
	NaturalEarthID int             `json:"natural_earth_id"`
	Code           *string         `json:"code"`
	Name           string          `json:"name"`
	ManualOnly     bool            `json:"manual_only"`
	Geometry       [][][][]float64 `json:"geometry"`
}
type sourceGeometry struct {
	Type     string    `json:"type"`
	Features []feature `json:"features"`
}
type serverRegion struct {
	Code       *string         `json:"code"`
	Name       string          `json:"name"`
	ManualOnly bool            `json:"manual_only,omitempty"`
	Geometry   [][][][]float64 `json:"geometry"`
}
type serverCatalog struct {
	CatalogVersion int            `json:"catalog_version"`
	Regions        []region       `json:"regions"`
	Features       []serverRegion `json:"features"`
}
type projection struct {
	CatalogVersion int      `json:"catalog_version"`
	Regions        []region `json:"regions"`
}

func main() {
	if err := run("."); err != nil {
		fmt.Fprintln(os.Stderr, "region generator:", err)
		os.Exit(1)
	}
}
func run(root string) error {
	var m manifest
	if err := readJSON(filepath.Join(root, "regions", "catalog.json"), &m); err != nil {
		return err
	}
	if !m.Publishable || m.SourceState != "checked-in" || m.CatalogVersion <= 0 || len(m.Regions) == 0 {
		return fmt.Errorf("catalog is not a publishable checked-in state")
	}
	seen := map[string]bool{}
	for i, r := range m.Regions {
		if len(r.Code) != 2 || r.Code != upper(r.Code) || r.Name == "" || seen[r.Code] {
			return fmt.Errorf("invalid region %q", r.Code)
		}
		if len(r.Mappings) == 0 {
			return fmt.Errorf("region %s lacks Natural Earth mappings", r.Code)
		}
		for _, mapping := range r.Mappings {
			if len(mapping) < 4 || mapping[:3] != "ne:" {
				return fmt.Errorf("region %s has invalid mapping %q", r.Code, mapping)
			}
		}
		seen[r.Code] = true
		if i > 0 && compare(m.Regions[i-1], r) > 0 {
			return fmt.Errorf("regions are not sorted")
		}
	}
	var g sourceGeometry
	if err := readJSON(filepath.Join(root, "regions", "geometry", "admin0-multipolygon.json"), &g); err != nil {
		return err
	}
	if g.Type != "FeatureCollection" || len(g.Features) == 0 {
		return fmt.Errorf("invalid source geometry")
	}
	mappedByCode := make(map[string]int, len(m.Regions))
	mappingByID := make(map[string]string)
	mappingIDs := make(map[string]bool)
	for _, r := range m.Regions {
		for _, id := range r.Mappings {
			if mappingIDs[id] {
				return fmt.Errorf("mapping %s is duplicated", id)
			}
			mappingIDs[id] = true
			mappingByID[id] = r.Code
		}
	}
	ids := map[int]bool{}
	features := make([]serverRegion, 0, len(g.Features))
	for _, f := range g.Features {
		if f.NaturalEarthID <= 0 || ids[f.NaturalEarthID] || len(f.Geometry) == 0 {
			return fmt.Errorf("invalid feature %d", f.NaturalEarthID)
		}
		ids[f.NaturalEarthID] = true
		mappingID := fmt.Sprintf("ne:%d", f.NaturalEarthID)
		if f.ManualOnly {
			if f.Code != nil {
				return fmt.Errorf("manual feature %d has a code", f.NaturalEarthID)
			}
			if _, ok := mappingIDs[mappingID]; ok {
				return fmt.Errorf("manual feature %d appears in public crosswalk", f.NaturalEarthID)
			}
		} else {
			if f.Code == nil || !seen[*f.Code] {
				return fmt.Errorf("feature %d has unmapped code", f.NaturalEarthID)
			}
			if mappingByID[mappingID] != *f.Code {
				return fmt.Errorf("feature %d mapping does not resolve to %s", f.NaturalEarthID, *f.Code)
			}
			mappedByCode[*f.Code]++
			delete(mappingIDs, mappingID)
		}
		features = append(features, serverRegion{Code: f.Code, Name: f.Name, ManualOnly: f.ManualOnly, Geometry: f.Geometry})
	}
	for code := range seen {
		if mappedByCode[code] != 1 {
			return fmt.Errorf("region %s has %d geometry mappings, want 1", code, mappedByCode[code])
		}
	}
	if len(mappingIDs) != 0 {
		return fmt.Errorf("%d crosswalk mappings have no geometry feature", len(mappingIDs))
	}
	publicRegions := make([]region, len(m.Regions))
	for i, r := range m.Regions {
		publicRegions[i] = region{Code: r.Code, Name: r.Name}
	}
	server := serverCatalog{CatalogVersion: m.CatalogVersion, Regions: publicRegions, Features: features}
	mobile := projection{CatalogVersion: m.CatalogVersion, Regions: publicRegions}
	if err := writeJSON(filepath.Join(root, "internal", "region", "catalog.gen.json"), server); err != nil {
		return err
	}
	return writeJSON(filepath.Join(root, "mobile", "assets", "regions", "regions.json"), mobile)
}
func readJSON(path string, v any) error {
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	if e = json.Unmarshal(b, v); e != nil {
		return fmt.Errorf("%s: %w", path, e)
	}
	return nil
}
func writeJSON(path string, v any) error {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	b = append(b, '\n')
	if e = os.MkdirAll(filepath.Dir(path), 0755); e != nil {
		return e
	}
	return os.WriteFile(path, b, 0644)
}
func upper(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'a' && b[i] <= 'z' {
			b[i] -= 32
		}
	}
	return string(b)
}
func compare(a, b region) int {
	al, bl := lower(a.Name), lower(b.Name)
	if al < bl {
		return -1
	}
	if al > bl {
		return 1
	}
	if a.Code < b.Code {
		return -1
	}
	if a.Code > b.Code {
		return 1
	}
	return 0
}
func lower(s string) string {
	b := []rune(s)
	for i, r := range b {
		if r >= 'A' && r <= 'Z' {
			b[i] = r + 32
		}
	}
	return string(b)
}
