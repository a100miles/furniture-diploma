package render

// swatch is the colour pair of one role: a light fill and a darker stroke.
type swatch struct {
	role   string
	fill   string
	stroke string
}

// palette is the single place where role colours are defined. The last entry
// is the default for unknown roles.
var palette = []swatch{
	{"bed", "#bcd4f2", "#2f5d9e"},
	{"nightstand", "#f1d9b5", "#9a6a2a"},
	{"wardrobe", "#d5c6ea", "#6a4a9c"},
	{"sofa", "#b9e2cc", "#2f7a55"},
	{"armchair", "#f6c9a6", "#b0531c"},
	{"coffee_table", "#ece7a8", "#8a8118"},
	{"tv_stand", "#c8d6dc", "#4a6572"},
	{"desk", "#f2c4c8", "#a63d48"},
	{"office_chair", "#d6d6d6", "#555555"},
	{"shelving", "#c9e4a8", "#52802a"},
	{"dresser", "#e6c3e0", "#8e3f84"},
	{"", "#e2e2e2", "#666666"},
}

// colourOf returns the swatch for a role, or the default one.
func colourOf(role string) swatch {
	for _, s := range palette {
		if s.role == role {
			return s
		}
	}
	return palette[len(palette)-1]
}

const (
	colourFloor     = "#fbfaf6"
	colourWall      = "#2b2b2b"
	colourGrid      = "#e4e4e4"
	colourDim       = "#555555"
	colourText      = "#222222"
	colourViolation = "#d32020"
	colourDoor      = "#7a5a2a"
	colourWindow    = "#3a7ca5"
)
