package main

import "testing"

func TestBuildWithCommittedData(t *testing.T) {
	const enriched = "../../../pipeline/data/mebel_kz.enriched.json"
	s, err := build(enriched, "../../../pipeline/data/mebel_kz.json", "http://127.0.0.1:8001", " http://a.test, ")
	if err != nil {
		t.Fatal(err)
	}
	if s.Designer.Products() == 0 || s.Shop.Len() < 1000 || s.AI == nil || len(s.Origins) != 1 {
		t.Errorf("got %d designer and %d shop products, AI %v, origins %q", s.Designer.Products(), s.Shop.Len(), s.AI, s.Origins)
	}
	if s, err = build(enriched, "demo", "off", ""); err != nil || s.Shop.Len() != 25 || s.AI != nil {
		t.Errorf("demo: %v", err)
	}
	if _, err = build(enriched, "missing.json", "off", ""); err == nil {
		t.Error("a missing catalogue must stop the server")
	}
}
