package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

func TestLoadProductsRoundTrip(t *testing.T) {
	products, err := LoadProducts("testdata/products.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(products) != 3 {
		t.Fatalf("got %d products, want 3", len(products))
	}
	corner := products[1]
	if corner.Shape.Kind != model.ShapeL || len(corner.Shape.Rects) != 2 || corner.Shape.Chaise != "either" {
		t.Errorf("L shape not loaded: %+v", corner.Shape)
	}
	if corner.Shape.Rects[1] != (model.Rect{X0: 400, Z0: 0, X1: 1400, Z1: 850}) {
		t.Errorf("rect = %+v", corner.Shape.Rects[1])
	}
	if products[2].Role != "" {
		t.Errorf("null role should load as empty, got %q", products[2].Role)
	}

	data, err := json.Marshal(products)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "again.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	again, err := LoadProducts(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(products, again) {
		t.Error("round trip changed the products")
	}
}

func TestLoadProductsErrors(t *testing.T) {
	if _, err := LoadProducts("testdata/missing.json"); err == nil {
		t.Error("missing file: want error")
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte(`{"not": "an array"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadProducts(bad); err == nil {
		t.Error("malformed file: want error")
	}
}
