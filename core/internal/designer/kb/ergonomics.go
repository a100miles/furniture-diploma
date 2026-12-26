package kb

// Constant is one ergonomic number with its source. Min, Max and Preferred are
// in millimetres; zero means the bound is not given.
type Constant struct {
	ID          string `yaml:"id"`
	MinMM       int    `yaml:"min_mm"`
	MaxMM       int    `yaml:"max_mm"`
	PreferredMM int    `yaml:"preferred_mm"`
	Source      string `yaml:"source"`
}

type ergonomicsDoc struct {
	Version   int        `yaml:"version"`
	Constants []Constant `yaml:"constants"`
}

// Ergonomic returns the constant with the given id, for example "walkway".
func (k *KB) Ergonomic(id string) (Constant, bool) {
	for _, c := range k.constants {
		if c.ID == id {
			return c, true
		}
	}
	return Constant{}, false
}

// Ergonomics returns all constants in file order. The caller owns the slice.
func (k *KB) Ergonomics() []Constant { return append([]Constant(nil), k.constants...) }

func (k *KB) buildErgonomics(d ergonomicsDoc) error {
	if len(d.Constants) == 0 {
		return fail(fileErgonomics, "constants", "must not be empty")
	}
	ids := make(map[string]bool, len(d.Constants))
	for i, c := range d.Constants {
		key := fmtIndex("constants", i)
		switch {
		case c.ID == "" || ids[c.ID]:
			return fail(fileErgonomics, key+".id", "must be set and unique, got %q", c.ID)
		case c.MinMM < 0 || c.MaxMM < 0 || c.PreferredMM < 0:
			return fail(fileErgonomics, key, "%s: millimetre values must not be negative", c.ID)
		case c.MinMM == 0 && c.MaxMM == 0 && c.PreferredMM == 0:
			return fail(fileErgonomics, key, "%s: needs min_mm, max_mm or preferred_mm", c.ID)
		case c.MaxMM > 0 && c.MinMM > c.MaxMM:
			return fail(fileErgonomics, key+".min_mm", "%s: exceeds max_mm", c.ID)
		case c.Source == "":
			return fail(fileErgonomics, key+".source", "%s: every number needs a source or \"team estimate\"", c.ID)
		}
		ids[c.ID] = true
	}
	k.constants = d.Constants
	return nil
}
