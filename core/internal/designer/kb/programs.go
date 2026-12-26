package kb

// Rule is one line of a furniture program (see programs.yaml for the meaning
// of the fields).
type Rule struct {
	ID       string   `yaml:"id"`
	Role     string   `yaml:"role"`
	Group    string   `yaml:"group"`
	Anchor   bool     `yaml:"anchor"`
	Required bool     `yaml:"required"`
	Utility  float64  `yaml:"utility"`
	Count    [2]int   `yaml:"count"` // [min, max]
	Types    []string `yaml:"types"`
	When     *When    `yaml:"when"`
}

// When is the structural condition of a rule. Every key that is set must hold;
// a nil When always holds. Occupant bounds and the lower area bound are
// inclusive, the upper area bound is exclusive, so that two rules for
// neighbouring size classes do not overlap.
type When struct {
	OccupantsMin  *int     `yaml:"occupants_min"`
	OccupantsMax  *int     `yaml:"occupants_max"`
	AreaMinM2     *float64 `yaml:"area_min_m2"`
	AreaMaxM2     *float64 `yaml:"area_max_m2"`
	ActivitiesAny []string `yaml:"activities_any"`
}

// Holds reports whether the condition is true for a room of areaM2 square
// metres with the given number of occupants and activities.
func (w *When) Holds(occupants int, areaM2 float64, activities []string) bool {
	if w == nil {
		return true
	}
	switch {
	case w.OccupantsMin != nil && occupants < *w.OccupantsMin,
		w.OccupantsMax != nil && occupants > *w.OccupantsMax,
		w.AreaMinM2 != nil && areaM2 < *w.AreaMinM2,
		w.AreaMaxM2 != nil && areaM2 >= *w.AreaMaxM2:
		return false
	}
	if len(w.ActivitiesAny) == 0 {
		return true
	}
	for _, want := range w.ActivitiesAny {
		for _, have := range activities {
			if want == have {
				return true
			}
		}
	}
	return false
}

// Program is the ordered list of slot rules of one room purpose.
type Program struct {
	Purpose string
	Rules   []Rule
}

type programsDoc struct {
	Version    int                   `yaml:"version"`
	Activities []string              `yaml:"activities"`
	Programs   map[string]programDoc `yaml:"programs"`
	Defaults   map[string]Rule       `yaml:"defaults"`
}

type programDoc struct {
	Rules []Rule `yaml:"rules"`
}

// Program returns the program of a room purpose.
func (k *KB) Program(purpose string) (Program, bool) {
	p, ok := k.programs[purpose]
	return p, ok
}

// Purposes returns the room purposes that have a program, sorted.
func (k *KB) Purposes() []string { return sortedKeys(k.programs) }

// DefaultRule returns the slot definition used when brief.require names a role
// that the program did not produce. Its ID is "<group>.<role>".
func (k *KB) DefaultRule(role string) (Rule, bool) {
	r, ok := k.defaults[role]
	return r, ok
}

func (k *KB) buildPrograms(d programsDoc) error {
	k.activities = make(map[string]bool, len(d.Activities))
	for _, a := range d.Activities {
		k.activities[a] = true
	}
	if len(d.Programs) == 0 {
		return fail(filePrograms, "programs", "must not be empty")
	}
	k.programs = make(map[string]Program, len(d.Programs))
	for _, purpose := range sortedKeys(d.Programs) {
		rules := d.Programs[purpose].Rules
		key := "programs." + purpose
		if len(rules) == 0 {
			return fail(filePrograms, key+".rules", "must not be empty")
		}
		ids := make(map[string]bool, len(rules))
		for i, r := range rules {
			rkey := fmtIndex(key+".rules", i)
			if ids[r.ID] {
				return fail(filePrograms, rkey+".id", "duplicate rule id %q", r.ID)
			}
			ids[r.ID] = true
			if r.ID == "" {
				return fail(filePrograms, rkey+".id", "must not be empty")
			}
			if err := k.checkRule(rkey, r); err != nil {
				return err
			}
		}
		k.programs[purpose] = Program{Purpose: purpose, Rules: rules}
	}
	return k.buildDefaults(d.Defaults)
}

// buildDefaults validates the per-role default slot definitions. Every role
// needs one, because brief.require may name any role.
func (k *KB) buildDefaults(defaults map[string]Rule) error {
	for _, role := range sortedKeys(defaults) {
		if !k.roleSet[role] {
			return fail(filePrograms, "defaults."+role, "unknown role")
		}
	}
	k.defaults = make(map[string]Rule, len(defaults))
	for _, role := range k.roles {
		r, ok := defaults[role]
		key := "defaults." + role
		switch {
		case !ok:
			return fail(filePrograms, key, "missing default slot for role")
		case r.ID != "" || r.Role != "":
			return fail(filePrograms, key, "id and role come from the key and the group; remove them")
		}
		r.Role = role
		r.ID = r.Group + "." + role
		if err := k.checkRule(key, r); err != nil {
			return err
		}
		k.defaults[role] = r
	}
	return nil
}

// checkRule validates one rule against the roles, groups and types.
func (k *KB) checkRule(key string, r Rule) error {
	if !k.roleSet[r.Role] {
		return fail(filePrograms, key+".role", "unknown role %q", r.Role)
	}
	g, ok := k.groups[r.Group]
	if !ok {
		return fail(filePrograms, key+".group", "unknown group %q", r.Group)
	}
	if _, member := g.Members[r.Role]; !member {
		return fail(filePrograms, key+".role", "role %q is not a member of group %q", r.Role, r.Group)
	}
	if r.Anchor && g.Anchor != r.Role {
		return fail(filePrograms, key+".anchor", "role %q is not the anchor of group %q", r.Role, r.Group)
	}
	if r.Utility < 0 || r.Utility > 1 {
		return fail(filePrograms, key+".utility", "must be in [0, 1], got %v", r.Utility)
	}
	// Optional slots may have min 0; the solver then decides whether to fill them.
	if r.Count[0] < 0 || r.Count[1] < 1 || r.Count[0] > r.Count[1] {
		return fail(filePrograms, key+".count", "want 0 <= min <= max and max >= 1, got %v", r.Count)
	}
	if r.Required && r.Count[0] < 1 {
		return fail(filePrograms, key+".count", "a required slot needs min >= 1, got %v", r.Count)
	}
	if err := k.checkTypes(key+".types", r); err != nil {
		return err
	}
	return k.checkWhen(key+".when", r.When)
}

func (k *KB) checkTypes(key string, r Rule) error {
	seen := make(map[string]bool, len(r.Types))
	for _, t := range r.Types {
		role, known := k.taxonomy[t]
		switch {
		case !known:
			return fail(filePrograms, key, "unknown type %q", t)
		case role != r.Role:
			return fail(filePrograms, key, "type %q does not fill role %q", t, r.Role)
		case seen[t]:
			return fail(filePrograms, key, "type %q is listed twice", t)
		}
		seen[t] = true
	}
	return nil
}

func (k *KB) checkWhen(key string, w *When) error {
	if w == nil {
		return nil
	}
	if w.OccupantsMin != nil && *w.OccupantsMin < 1 {
		return fail(filePrograms, key+".occupants_min", "must be at least 1, got %d", *w.OccupantsMin)
	}
	if w.OccupantsMin != nil && w.OccupantsMax != nil && *w.OccupantsMin > *w.OccupantsMax {
		return fail(filePrograms, key+".occupants_max", "is below occupants_min")
	}
	if w.AreaMinM2 != nil && *w.AreaMinM2 <= 0 {
		return fail(filePrograms, key+".area_min_m2", "must be positive, got %v", *w.AreaMinM2)
	}
	if w.AreaMinM2 != nil && w.AreaMaxM2 != nil && *w.AreaMinM2 >= *w.AreaMaxM2 {
		return fail(filePrograms, key+".area_max_m2", "must exceed area_min_m2")
	}
	for _, a := range w.ActivitiesAny {
		if !k.activities[a] {
			return fail(filePrograms, key+".activities_any", "unknown activity %q", a)
		}
	}
	return nil
}
