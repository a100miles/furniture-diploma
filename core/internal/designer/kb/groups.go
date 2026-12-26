package kb

import (
	"sort"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// Group is a functional group of roles that belong together.
type Group struct {
	Name    string
	Anchor  string // role the group is arranged around, may be empty
	Members map[string]Member
}

// Member is one role of a group.
type Member struct {
	// WithAnchor is true when the member always comes with the group's anchor.
	WithAnchor bool
	Place      []model.PlaceOption
}

// WithAnchorRoles returns the roles that always come with the anchor, sorted.
func (g Group) WithAnchorRoles() []string {
	var roles []string
	for role, m := range g.Members {
		if m.WithAnchor {
			roles = append(roles, role)
		}
	}
	sort.Strings(roles)
	return roles
}

type groupsDoc struct {
	Version int                 `yaml:"version"`
	Groups  map[string]groupDoc `yaml:"groups"`
}

type groupDoc struct {
	Anchor  string               `yaml:"anchor"`
	Members map[string]memberDoc `yaml:"members"`
}

type memberDoc struct {
	WithAnchor bool       `yaml:"with_anchor"`
	Place      []placeDoc `yaml:"place"`
}

type placeDoc struct {
	Kind    string   `yaml:"kind"`
	RefRole string   `yaml:"ref_role"`
	Sides   []string `yaml:"sides"`
	Align   string   `yaml:"align"`
	GapMM   [2]int   `yaml:"gap_mm"`
	Facing  string   `yaml:"facing"`
	Prefer  []string `yaml:"prefer"`
}

// Group returns the group with the given name.
func (k *KB) Group(name string) (Group, bool) {
	g, ok := k.groups[name]
	return g, ok
}

// PlaceOptions returns the allowed place options of a role in a group, in
// order of preference. The result is a deep copy, so a slot may keep it.
func (k *KB) PlaceOptions(group, role string) ([]model.PlaceOption, bool) {
	g, ok := k.groups[group]
	if !ok {
		return nil, false
	}
	m, ok := g.Members[role]
	if !ok {
		return nil, false
	}
	out := make([]model.PlaceOption, len(m.Place))
	for i, p := range m.Place {
		p.Sides = append([]string(nil), p.Sides...)
		p.Prefer = append([]string(nil), p.Prefer...)
		out[i] = p
	}
	return out, true
}

func (k *KB) buildGroups(d groupsDoc) error {
	if len(d.Groups) == 0 {
		return fail(fileGroups, "groups", "must not be empty")
	}
	k.groups = make(map[string]Group, len(d.Groups))
	for _, name := range sortedKeys(d.Groups) {
		g, err := k.groupFrom(name, d.Groups[name])
		if err != nil {
			return err
		}
		k.groups[name] = g
	}
	return nil
}

func (k *KB) groupFrom(name string, d groupDoc) (Group, error) {
	key := "groups." + name
	if len(d.Members) == 0 {
		return Group{}, fail(fileGroups, key+".members", "must not be empty")
	}
	if d.Anchor != "" {
		m, ok := d.Members[d.Anchor]
		if !ok {
			return Group{}, fail(fileGroups, key+".anchor", "role %q is not a member", d.Anchor)
		}
		if m.WithAnchor {
			return Group{}, fail(fileGroups, key+".members."+d.Anchor+".with_anchor", "the anchor cannot come with itself")
		}
	}
	g := Group{Name: name, Anchor: d.Anchor, Members: make(map[string]Member, len(d.Members))}
	for _, role := range sortedKeys(d.Members) {
		mkey := key + ".members." + role
		if !k.roleSet[role] {
			return Group{}, fail(fileGroups, mkey, "unknown role")
		}
		md := d.Members[role]
		if len(md.Place) == 0 {
			return Group{}, fail(fileGroups, mkey+".place", "must not be empty")
		}
		m := Member{WithAnchor: md.WithAnchor}
		for i, p := range md.Place {
			opt, err := k.placeFrom(fmtIndex(mkey+".place", i), role, p)
			if err != nil {
				return Group{}, err
			}
			m.Place = append(m.Place, opt)
		}
		g.Members[role] = m
	}
	return g, nil
}

// snapHints are the values "prefer" may hold.
var snapHints = map[string]bool{"wall_center": true, "corner": true, "near_window": true, "away_from_door": true}

// placeFrom validates one place option of role and converts it. Which fields
// are allowed depends on the kind, so a field that the solver would ignore is
// reported instead of silently dropped.
func (k *KB) placeFrom(key, role string, p placeDoc) (model.PlaceOption, error) {
	opt := model.PlaceOption{Kind: p.Kind, RefRole: p.RefRole, Sides: p.Sides, Align: p.Align,
		GapMM: p.GapMM, Facing: p.Facing, Prefer: p.Prefer}
	if p.GapMM[0] < 0 || p.GapMM[0] > p.GapMM[1] {
		return opt, fail(fileGroups, key+".gap_mm", "want 0 <= min <= max, got %v", p.GapMM)
	}
	switch p.Kind {
	case model.AttachWall:
		if p.RefRole != "" || len(p.Sides) > 0 || p.Align != "" || p.Facing != "" {
			return opt, fail(fileGroups, key, "kind wall takes only gap_mm and prefer")
		}
		for _, h := range p.Prefer {
			if !snapHints[h] {
				return opt, fail(fileGroups, key+".prefer", "unknown snap hint %q", h)
			}
		}
		return opt, nil
	case model.AttachBeside, model.AttachFrontOf, model.AttachOpposite:
	default:
		return opt, fail(fileGroups, key+".kind", "must be wall, beside, front_of or opposite, got %q", p.Kind)
	}
	if !k.roleSet[p.RefRole] || p.RefRole == role {
		return opt, fail(fileGroups, key+".ref_role", "must be a known role other than %q, got %q", role, p.RefRole)
	}
	if len(p.Prefer) > 0 {
		return opt, fail(fileGroups, key+".prefer", "only kind wall takes prefer")
	}
	return opt, checkRelativeFields(key, p)
}

// checkRelativeFields validates the kind-specific fields of beside, front_of
// and opposite options.
func checkRelativeFields(key string, p placeDoc) error {
	switch p.Kind {
	case model.AttachBeside:
		if len(p.Sides) == 0 {
			return fail(fileGroups, key+".sides", "kind beside needs at least one side")
		}
		for _, s := range p.Sides {
			if s != "left" && s != "right" {
				return fail(fileGroups, key+".sides", "must be left or right, got %q", s)
			}
		}
		if p.Align != "back" && p.Align != "front" && p.Align != "center" {
			return fail(fileGroups, key+".align", "must be back, front or center, got %q", p.Align)
		}
		if p.Facing != "" {
			return fail(fileGroups, key+".facing", "kind beside takes no facing")
		}
	case model.AttachFrontOf:
		if p.Facing != "ref" && p.Facing != "same" {
			return fail(fileGroups, key+".facing", "must be ref or same, got %q", p.Facing)
		}
		if len(p.Sides) > 0 || p.Align != "" {
			return fail(fileGroups, key, "kind front_of takes no sides or align")
		}
	default: // opposite
		if len(p.Sides) > 0 || p.Align != "" || p.Facing != "" {
			return fail(fileGroups, key, "kind opposite takes only ref_role and gap_mm")
		}
	}
	return nil
}
