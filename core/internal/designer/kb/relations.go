package kb

// Relation kinds.
const (
	RelationDistance   = "distance"
	RelationFacing     = "facing"
	RelationNearWindow = "near_window"
	RelationSymmetry   = "symmetry"
)

// Relation is a soft design preference between two roles. The solver rewards it
// and never enforces it. ToRole is empty for near_window; MinMM and MaxMM are
// used by distance only.
type Relation struct {
	ID       string `yaml:"id"`
	Kind     string `yaml:"kind"`
	FromRole string `yaml:"from_role"`
	ToRole   string `yaml:"to_role"`
	MinMM    int    `yaml:"min_mm"`
	MaxMM    int    `yaml:"max_mm"`
	Source   string `yaml:"source"`
}

type relationsDoc struct {
	Version   int        `yaml:"version"`
	Relations []Relation `yaml:"relations"`
}

// Relations returns the soft relations in file order. The caller owns the slice.
func (k *KB) Relations() []Relation { return append([]Relation(nil), k.relations...) }

func (k *KB) buildRelations(d relationsDoc) error {
	ids := make(map[string]bool, len(d.Relations))
	for i, r := range d.Relations {
		key := fmtIndex("relations", i)
		if r.ID == "" || ids[r.ID] {
			return fail(fileRelations, key+".id", "must be set and unique, got %q", r.ID)
		}
		ids[r.ID] = true
		if err := k.checkRelation(key, r); err != nil {
			return err
		}
	}
	k.relations = d.Relations
	return nil
}

func (k *KB) checkRelation(key string, r Relation) error {
	if !k.roleSet[r.FromRole] {
		return fail(fileRelations, key+".from_role", "unknown role %q", r.FromRole)
	}
	if r.Source == "" {
		return fail(fileRelations, key+".source", "every relation needs a source or \"team estimate\"")
	}
	switch r.Kind {
	case RelationNearWindow:
		if r.ToRole != "" {
			return fail(fileRelations, key+".to_role", "kind near_window takes no to_role")
		}
		return noRange(key, r)
	case RelationDistance, RelationFacing, RelationSymmetry:
	default:
		return fail(fileRelations, key+".kind", "must be distance, facing, near_window or symmetry, got %q", r.Kind)
	}
	if !k.roleSet[r.ToRole] {
		return fail(fileRelations, key+".to_role", "unknown role %q", r.ToRole)
	}
	if r.Kind != RelationDistance {
		return noRange(key, r)
	}
	if r.MinMM < 0 || r.MaxMM <= 0 || r.MinMM > r.MaxMM {
		return fail(fileRelations, key+".min_mm", "want 0 <= min_mm <= max_mm and max_mm > 0, got %d and %d", r.MinMM, r.MaxMM)
	}
	return nil
}

func noRange(key string, r Relation) error {
	if r.MinMM != 0 || r.MaxMM != 0 {
		return fail(fileRelations, key+".min_mm", "kind %s takes no range", r.Kind)
	}
	return nil
}
