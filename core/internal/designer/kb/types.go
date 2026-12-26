package kb

import (
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// Wall affinity values of a type profile.
const (
	WallRequired  = "required"  // the back must stand against a wall
	WallPreferred = "preferred" // the back should stand against a wall
	WallFree      = "free"      // any position
)

// TypeProfile is the placement profile of one furniture type.
type TypeProfile struct {
	Role           string
	Wall           string
	BackGapMM      int // default gap between the back and the wall
	Zones          []model.Zone
	Access         []model.AccessZone
	ShipsAssembled bool // rule H8 applies to an assembled item
}

type typesDoc struct {
	Version  int                   `yaml:"version"`
	Roles    []string              `yaml:"roles"`
	Taxonomy map[string]string     `yaml:"taxonomy"`
	Profiles map[string]profileDoc `yaml:"profiles"`
}

type profileDoc struct {
	Wall           string      `yaml:"wall"`
	BackGapMM      int         `yaml:"back_gap_mm"`
	Zones          []zoneDoc   `yaml:"zones"`
	Access         []accessDoc `yaml:"access"`
	ShipsAssembled bool        `yaml:"ships_assembled"`
}

type zoneDoc struct {
	Side       string   `yaml:"side"`
	DepthMM    int      `yaml:"depth_mm"`
	Companions []string `yaml:"companions"`
	AnyOf      string   `yaml:"any_of"`
}

type accessDoc struct {
	Side    string `yaml:"side"`
	DepthMM int    `yaml:"depth_mm"`
}

// Profile returns the placement profile of a type. It reports false for an
// unknown type and for a type without a role. The result is a copy.
func (k *KB) Profile(typeID string) (TypeProfile, bool) {
	p, ok := k.profiles[typeID]
	if !ok {
		return TypeProfile{}, false
	}
	zones := make([]model.Zone, len(p.Zones))
	for i, z := range p.Zones {
		z.Companions = append([]string(nil), z.Companions...)
		zones[i] = z
	}
	p.Zones = zones
	p.Access = append([]model.AccessZone(nil), p.Access...)
	return p, true
}

// isSide reports whether s names a side of an item.
func isSide(s string) bool {
	switch s {
	case "front", "back", "left", "right":
		return true
	}
	return false
}

func (k *KB) buildTypes(d typesDoc) error {
	if len(d.Roles) == 0 {
		return fail(fileTypes, "roles", "must not be empty")
	}
	k.roleSet = make(map[string]bool, len(d.Roles))
	for i, role := range d.Roles {
		if role == "" || k.roleSet[role] {
			return fail(fileTypes, "roles", "entry %d is empty or repeated: %q", i, role)
		}
		k.roleSet[role] = true
	}
	k.roles = d.Roles

	// A null role in the taxonomy decodes to "".
	for _, id := range sortedKeys(d.Taxonomy) {
		if role := d.Taxonomy[id]; role != "" && !k.roleSet[role] {
			return fail(fileTypes, "taxonomy."+id, "unknown role %q", role)
		}
	}
	k.taxonomy = d.Taxonomy

	k.profiles = make(map[string]TypeProfile, len(d.Profiles))
	for _, id := range sortedKeys(d.Profiles) {
		role, known := d.Taxonomy[id]
		switch {
		case !known:
			return fail(fileTypes, "profiles."+id, "type is not in the taxonomy")
		case role == "":
			return fail(fileTypes, "profiles."+id, "type has no role; only types with a role get a profile")
		}
		p, err := k.profileFrom(id, role, d.Profiles[id])
		if err != nil {
			return err
		}
		k.profiles[id] = p
	}
	for _, id := range sortedKeys(d.Taxonomy) {
		if _, has := k.profiles[id]; d.Taxonomy[id] != "" && !has {
			return fail(fileTypes, "profiles."+id, "missing profile for a type with role %q", d.Taxonomy[id])
		}
	}
	return nil
}

func (k *KB) profileFrom(id, role string, d profileDoc) (TypeProfile, error) {
	key := "profiles." + id
	switch d.Wall {
	case WallRequired, WallPreferred, WallFree:
	default:
		return TypeProfile{}, fail(fileTypes, key+".wall", "must be required, preferred or free, got %q", d.Wall)
	}
	if d.BackGapMM < 0 {
		return TypeProfile{}, fail(fileTypes, key+".back_gap_mm", "must not be negative, got %d", d.BackGapMM)
	}
	p := TypeProfile{Role: role, Wall: d.Wall, BackGapMM: d.BackGapMM, ShipsAssembled: d.ShipsAssembled}
	for i, z := range d.Zones {
		zkey := fmtIndex(key+".zones", i)
		if !isSide(z.Side) {
			return TypeProfile{}, fail(fileTypes, zkey+".side", "must be front, back, left or right, got %q", z.Side)
		}
		if z.DepthMM <= 0 {
			return TypeProfile{}, fail(fileTypes, zkey+".depth_mm", "must be positive, got %d", z.DepthMM)
		}
		for _, c := range z.Companions {
			if !k.roleSet[c] {
				return TypeProfile{}, fail(fileTypes, zkey+".companions", "unknown role %q", c)
			}
		}
		p.Zones = append(p.Zones, model.Zone{Side: z.Side, DepthMM: z.DepthMM, Companions: z.Companions, AnyOf: z.AnyOf})
	}
	for i, a := range d.Access {
		akey := fmtIndex(key+".access", i)
		if !isSide(a.Side) {
			return TypeProfile{}, fail(fileTypes, akey+".side", "must be front, back, left or right, got %q", a.Side)
		}
		if a.DepthMM <= 0 {
			return TypeProfile{}, fail(fileTypes, akey+".depth_mm", "must be positive, got %d", a.DepthMM)
		}
		p.Access = append(p.Access, model.AccessZone{Side: a.Side, DepthMM: a.DepthMM})
	}
	return p, nil
}
