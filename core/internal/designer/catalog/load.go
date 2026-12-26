package catalog

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// LoadProducts reads an enriched catalogue (a JSON array of products,
// spec/schemas/product.schema.json). A null role in the file becomes "".
func LoadProducts(path string) ([]model.Product, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("load products: %w", err)
	}
	var products []model.Product
	if err := json.Unmarshal(data, &products); err != nil {
		return nil, fmt.Errorf("load products %s: %w", path, err)
	}
	return products, nil
}
