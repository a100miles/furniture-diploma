// Package shop is the furniture catalogue behind /api: products of one store
// with derived styles and colours, and the explained budget recommendations.
//
// Lengths are metres and prices are tenge.
package shop

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
)

// demoData is a fixed set of 25 pieces for tests and offline demos.
//
//go:embed data/demo.json
var demoData []byte

// Styles in the order they are listed for a product.
var Styles = []string{"scandinavian", "modern", "classic", "loft", "minimalist"}

// Item is a product the planner can place.
type Item struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Category    string   `json:"category"`
	Styles      []string `json:"styles"`
	Width       float64  `json:"width"`
	Depth       float64  `json:"depth"`
	Height      float64  `json:"height"`
	Price       int      `json:"price"`
	Color       string   `json:"color"`
	AgainstWall bool     `json:"against_wall"`
	URL         *string  `json:"url"`
}

// Catalogue is read once and never changes.
type Catalogue struct {
	items []Item
	byID  map[string]int
}

// Demo is the embedded catalogue.
func Demo() (*Catalogue, error) {
	var items []Item
	if err := json.Unmarshal(demoData, &items); err != nil {
		return nil, fmt.Errorf("demo catalogue: %w", err)
	}
	return build(items)
}

// Load reads the output of the catalogue pipeline, pipeline/data/<store>.json.
func Load(path string) (*Catalogue, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rows []row
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	items := make([]Item, len(rows))
	for i, r := range rows {
		items[i] = r.item()
	}
	return build(items)
}

func build(items []Item) (*Catalogue, error) {
	c := &Catalogue{items, make(map[string]int, len(items))}
	for i, item := range items {
		if item.ID == "" || item.Width <= 0 || item.Depth <= 0 || item.Height <= 0 || item.Price < 0 {
			return nil, fmt.Errorf("catalogue: item %d (%q) has no id, size or price", i, item.ID)
		}
		c.byID[item.ID] = i
	}
	return c, nil
}

// Len is the number of products.
func (c *Catalogue) Len() int { return len(c.items) }

// Get finds a product by id.
func (c *Catalogue) Get(id string) (Item, bool) {
	i, ok := c.byID[id]
	if !ok {
		return Item{}, false
	}
	return c.items[i], true
}

// Filter narrows a search. Zero values match everything.
type Filter struct {
	Category string
	Style    string
	MaxPrice *int
}

// Search lists the matching products in catalogue order.
func (c *Catalogue) Search(f Filter) []Item {
	out := []Item{}
	for _, item := range c.items {
		if (f.Category == "" || item.Category == f.Category) && (f.Style == "" || slices.Contains(item.Styles, f.Style)) &&
			(f.MaxPrice == nil || item.Price <= *f.MaxPrice) {
			out = append(out, item)
		}
	}
	return out
}

// Categories lists the categories that have products.
func (c *Catalogue) Categories() []string {
	out := []string{}
	for _, item := range c.items {
		if !slices.Contains(out, item.Category) {
			out = append(out, item.Category)
		}
	}
	slices.Sort(out)
	return out
}

// row is a product as the pipeline stores it, in centimetres.
type row struct {
	Store      string  `json:"store"`
	ExternalID string  `json:"external_id"`
	Category   string  `json:"category"`
	Name       string  `json:"name"`
	Width      float64 `json:"width_cm"`
	Depth      float64 `json:"depth_cm"`
	Height     float64 `json:"height_cm"`
	Price      int     `json:"price_kzt"`
	Color      string  `json:"color"`
	URL        *string `json:"url"`
}

var againstWall = []string{"sofa", "bed", "wardrobe", "tv_stand", "bookshelf", "desk", "nightstand"}

func (r row) item() Item {
	color, ok := colors[strings.ToLower(r.Color)]
	if !ok {
		color = "#cccccc"
	}
	return Item{ID: r.Store + "-" + r.ExternalID, Name: r.Name, Category: r.Category, Styles: guessStyles(r.Name),
		Width: r.Width / 100, Depth: r.Depth / 100, Height: r.Height / 100, Price: r.Price, Color: color,
		AgainstWall: slices.Contains(againstWall, r.Category), URL: r.URL}
}

// colors are the store's colour names and their swatches.
var colors = map[string]string{
	"бежевый": "#d8c3a5", "серый": "#9a9a9a", "зеленый": "#6b8f5e", "белый": "#f2f2f0", "коричневый": "#7a5236",
	"оранжевый": "#d9823b", "черный": "#2b2b2b", "синий": "#34508a", "молочный": "#efe8dc", "оливковый": "#7d7f45",
	"красный": "#a8322d", "светлое дерево": "#c9a77c", "терракотовый": "#b5583c", "желтый": "#e0b93f",
	"розовый": "#d9a0a8", "голубой": "#8fb8d8", "графитовый": "#474a4f", "темное дерево": "#5a3d2b",
	"бордовый": "#6d1f2c", "мятный": "#a8d5c2", "кремовый": "#f1e6c8", "горчичный": "#c49a2c", "фиолетовый": "#6c4f8a",
}

// styleWords are words in a product name and the styles they suggest. They
// stand in for CLIP-based style tagging (DIP-28) and are not validated.
var styleWords = map[string][]string{
	"лофт": {"loft"}, "черный": {"loft"}, "экокожа": {"loft"}, "темное дерево": {"loft", "classic"},
	"дуб": {"scandinavian"}, "орех": {"scandinavian", "classic"}, "дерево": {"scandinavian"},
	"древесный": {"scandinavian"}, "натуральный": {"scandinavian"}, "букле": {"scandinavian", "minimalist"},
	"рогожка": {"scandinavian"}, "шенилл": {"modern"}, "велюр": {"modern"}, "вельвет": {"modern"},
	"белый": {"minimalist"}, "молочный": {"minimalist", "scandinavian"}, "светло-серый": {"minimalist"},
	"графитовый": {"minimalist", "modern"}, "бордовый": {"classic"}, "коричневый": {"classic"},
	"золотистый": {"classic"}, "кремовый": {"classic"}, "терракотовый": {"modern"}, "оливковый": {"modern"},
	"латте": {"scandinavian"},
}

func guessStyles(name string) []string {
	name = strings.ToLower(name)
	found := map[string]bool{}
	for word, styles := range styleWords {
		if strings.Contains(name, word) {
			for _, s := range styles {
				found[s] = true
			}
		}
	}
	out := []string{}
	for _, s := range Styles {
		if found[s] {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return []string{"modern"}
	}
	return out
}
