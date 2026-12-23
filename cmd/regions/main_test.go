package main

import (
	"path/filepath"
	"testing"
)

func TestCatalogProvenanceAndGenerationState(t *testing.T) {
	root := filepath.Join("..", "..")
	var m manifest
	if err := readJSON(filepath.Join(root, "regions", "catalog.json"), &m); err != nil {
		t.Fatal(err)
	}
	if !m.Publishable || m.SourceState != "checked-in" || m.CatalogVersion <= 0 || len(m.Regions) == 0 {
		t.Fatal("catalog is not publishable")
	}
	var generated serverCatalog
	if err := readJSON(filepath.Join(root, "internal", "region", "catalog.gen.json"), &generated); err != nil {
		t.Fatal(err)
	}
	var mobile projection
	if err := readJSON(filepath.Join(root, "mobile", "assets", "regions", "regions.json"), &mobile); err != nil {
		t.Fatal(err)
	}
	if generated.CatalogVersion != m.CatalogVersion || mobile.CatalogVersion != m.CatalogVersion || len(generated.Regions) != len(m.Regions) || len(mobile.Regions) != len(m.Regions) {
		t.Fatal("generated version/count drift")
	}
	for i := range m.Regions {
		if generated.Regions[i].Code != m.Regions[i].Code || generated.Regions[i].Name != m.Regions[i].Name || mobile.Regions[i].Code != m.Regions[i].Code || mobile.Regions[i].Name != m.Regions[i].Name {
			t.Fatal("generated projection drift")
		}
	}
	var archive struct {
		Provenance struct {
			Checksum string `json:"dataset_sha256"`
		} `json:"provenance"`
	}
	if err := readJSON(filepath.Join(root, "regions", "catalog.json"), &archive); err != nil {
		t.Fatal(err)
	}
	if len(archive.Provenance.Checksum) != 64 {
		t.Fatal("missing checksum")
	}
}
