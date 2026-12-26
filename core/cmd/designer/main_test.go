package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/engine"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// writeCatalogue writes a small catalogue: two beds and two wardrobes, enough
// for a bedroom of one occupant.
func writeCatalogue(t *testing.T, dir string) string {
	t.Helper()
	p := func(id, typ, role string, w, d, h, price int) model.Product {
		return model.Product{ID: id, Store: "test", ExternalID: id, Name: "Product " + id, Category: "c", SourceCategory: "c",
			Type: typ, Role: role, DimsMM: [3]int{w, d, h}, PriceKZT: price, FamilyID: id, Shape: model.Shape{Kind: "rect"}}
	}
	products := []model.Product{
		p("b1", "bed.single", "bed", 1000, 2000, 900, 90000), p("b2", "bed.single", "bed", 900, 2000, 900, 70000),
		p("w1", "wardrobe.hinged", "wardrobe", 1000, 550, 2200, 150000), p("w2", "wardrobe.hinged", "wardrobe", 800, 550, 2200, 110000),
	}
	data, err := json.Marshal(products)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "catalogue.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestQuickForm(t *testing.T) {
	dir := t.TempDir()
	cat := writeCatalogue(t, dir)
	var out, errOut bytes.Buffer
	args := []string{"-catalog", cat, "-purpose", "bedroom", "-w", "4000", "-l", "3500", "-budget", "900000", "-occupants", "1",
		"-out", filepath.Join(dir, "resp.json"), "-svg", filepath.Join(dir, "svg"), "-k", "2"}
	if err := run(args, &out, &errOut); err != nil {
		t.Fatalf("run: %v\n%s", err, errOut.String())
	}
	for _, want := range []string{"Proposal 1: Best overall", "shopping list:", "facts:", "stats:"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("summary lacks %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "elapsed") || !strings.Contains(errOut.String(), "elapsed") {
		t.Error("elapsed time must go to stderr only")
	}
	data, err := os.ReadFile(filepath.Join(dir, "resp.json"))
	if err != nil {
		t.Fatal(err)
	}
	var resp engine.Response
	if err := json.Unmarshal(data, &resp); err != nil || len(resp.Proposals) == 0 || len(resp.Proposals) > 2 {
		t.Fatalf("bad response JSON (err %v, %d proposals)", err, len(resp.Proposals))
	}
	if strings.Contains(string(data), "elapsed") {
		t.Error("time in the JSON")
	}
	svg, err := os.ReadFile(filepath.Join(dir, "svg", "bedroom_1.svg"))
	if err != nil || !strings.Contains(string(svg), "bedroom - Best overall") || !strings.Contains(string(svg), "points - ") {
		t.Errorf("svg missing or without title (err %v)", err)
	}
}

func TestRequestFile(t *testing.T) {
	dir := t.TempDir()
	cat := writeCatalogue(t, dir)
	req := quickForm{purpose: "bedroom", width: 4200, length: 3600, budget: 800000, occupants: 1}.request()
	data, _ := json.Marshal(req)
	reqPath := filepath.Join(dir, "req.json")
	if err := os.WriteFile(reqPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if err := run([]string{"-catalog", cat, "-request", reqPath}, &out, &errOut); err != nil {
		t.Fatalf("run: %v", err)
	}
	if !strings.Contains(out.String(), "bedroom, room 4200 x 3600 mm, budget 800 000 KZT") {
		t.Errorf("unexpected summary:\n%s", out.String())
	}
}

func TestBadArguments(t *testing.T) {
	var out, errOut bytes.Buffer
	if err := run(nil, &out, &errOut); err == nil {
		t.Error("no request and no quick form must fail")
	}
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.json")
	_ = os.WriteFile(bad, []byte(`{"room": {}, "brief": {}, "typo": 1}`), 0o644)
	if err := run([]string{"-request", bad, "-catalog", writeCatalogue(t, dir)}, &out, &errOut); err == nil {
		t.Error("an unknown field must fail")
	}
	if err := run([]string{"-request", bad, "-purpose", "bedroom"}, &out, &errOut); err == nil {
		t.Error("both forms must fail")
	}
}

func TestShorten(t *testing.T) {
	if got := shorten("Распашной шкаф Кимбол 2.1-80x250 Белый"); got != "Распашной шкаф Кимбол" {
		t.Errorf("got %q", got)
	}
	if got := shorten("Очень-длинное-название-без-пробелов-совсем"); len([]rune(got)) > labelRunes {
		t.Errorf("not shortened: %q", got)
	}
}

func TestTasteDecidesTheProduct(t *testing.T) {
	dir := t.TempDir()
	cat := writeCatalogue(t, dir)
	taste := filepath.Join(dir, "taste.json")
	if err := os.WriteFile(taste, []byte(`{"b1": 0.1, "b2": 0.9, "w1": 0.5}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	args := []string{"-catalog", cat, "-taste", taste, "-purpose", "bedroom", "-budget", "900000", "-k", "1"}
	if err := run(args, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if s := out.String(); !strings.Contains(s, "Product b2") || strings.Contains(s, "Product w2") {
		t.Errorf("want the preferred bed b2 and no unrated wardrobe w2:\n%s", s)
	}
}

func TestCheckReportsBrokenRules(t *testing.T) {
	const room = `"room": {"polygon_mm": [[0,0],[4000,0],[4000,3500],[0,3500]], "height_mm": 2700}`
	node := func(id, x string) string {
		return `{"id": "` + id + `", "role": "armchair", "types": ["armchair"], "product": "p", "dims_mm": [800,800,800], "pose": {"x_mm": ` + x + `, "z_mm": 1000, "rot_deg": 0}}`
	}
	for _, tc := range []struct{ name, x, want string }{
		{"apart", "3000", ""}, {"overlapping", "1300", "H2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "design.json")
			body := `{` + room + `, "nodes": [` + node("a", "1000") + `,` + node("b", tc.x) + `]}`
			if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			if err := run([]string{"-check", path}, &out, &errOut); err != nil {
				t.Fatal(err)
			}
			var got []model.Violation
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatalf("%v: %s", err, out.String())
			}
			if tc.want == "" && len(got) != 0 || tc.want != "" && (len(got) != 1 || got[0].Rule != tc.want) {
				t.Errorf("got %+v, want rule %q", got, tc.want)
			}
		})
	}
}
