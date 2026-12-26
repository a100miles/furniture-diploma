// Package program turns a room and a brief into the furniture program: the
// list of slots the room should contain (system-design.md, section 9.1, stage
// S1). All design knowledge comes from the knowledge base; this package only
// selects, adjusts and orders it.
package program

import (
	"fmt"
	"math"
	"strings"

	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// Synthesize returns the slots for a room and a brief, in program order.
//
// It takes the program of brief.Purpose, keeps the rules whose condition
// holds, removes the roles in brief.Exclude and makes the roles in brief.Require
// required. A required role that the program did not produce is added from the
// knowledge base defaults together with the members its group always brings
// (a desk brings its chair). Place options that refer to a role absent from the
// result are dropped; an optional slot left without any option is dropped too.
func Synthesize(k *kb.KB, room model.Room, brief model.Brief) ([]model.Slot, error) {
	prog, ok := k.Program(brief.Purpose)
	if !ok {
		return nil, fmt.Errorf("program: unknown purpose %q (known: %s)",
			brief.Purpose, strings.Join(k.Purposes(), ", "))
	}
	if err := checkRoles(k, brief); err != nil {
		return nil, err
	}
	rules := applicable(prog.Rules, room, brief)
	rules = applyRequire(k, rules, brief)
	applyLimit(rules, brief.Limit)
	return buildSlots(k, rules)
}

// checkRoles rejects unknown roles and a role that is both required and excluded.
func checkRoles(k *kb.KB, brief model.Brief) error {
	for _, list := range []struct {
		name  string
		roles []string
	}{{"require", brief.Require}, {"exclude", brief.Exclude}} {
		for _, role := range list.roles {
			if !k.HasRole(role) {
				return fmt.Errorf("program: brief.%s names unknown role %q", list.name, role)
			}
		}
	}
	excluded := roleSet(brief.Exclude)
	for _, role := range brief.Require {
		if excluded[role] {
			return fmt.Errorf("program: role %q is both required and excluded", role)
		}
	}
	return nil
}

// applicable keeps the rules that are not excluded and whose condition holds.
func applicable(rules []kb.Rule, room model.Room, brief model.Brief) []kb.Rule {
	occupants := max(brief.Occupants, 1)
	area := areaM2(room)
	excluded := roleSet(brief.Exclude)
	var out []kb.Rule
	for _, r := range rules {
		if !excluded[r.Role] && r.When.Holds(occupants, area, brief.Activities) {
			out = append(out, r)
		}
	}
	return out
}

// areaM2 is the floor area of the room polygon in square metres.
func areaM2(room model.Room) float64 {
	return math.Abs(float64(model.SignedArea2(room.Polygon))) / 2e6
}

// applyRequire makes every required role required, adding it (and the members
// its group brings) from the defaults when the program has no slot for it.
func applyRequire(k *kb.KB, rules []kb.Rule, brief model.Brief) []kb.Rule {
	excluded := roleSet(brief.Exclude)
	done := map[string]bool{}
	for _, role := range brief.Require {
		if done[role] {
			continue
		}
		done[role] = true
		if !forceRequired(rules, role) {
			def, _ := k.DefaultRule(role) // kb guarantees a default for every role
			def.Required = true
			def.Count[0] = max(def.Count[0], 1)
			rules = append(rules, def)
		}
		rules = addCompanions(k, rules, role, excluded)
	}
	return rules
}

// applyLimit lowers the maximum count of the limited roles, but not below the
// minimum of the rule.
func applyLimit(rules []kb.Rule, limit map[string]int) {
	for i, r := range rules {
		if n, ok := limit[r.Role]; ok {
			rules[i].Count[1] = max(min(r.Count[1], n), r.Count[0], 1)
		}
	}
}

// forceRequired marks the rules of role as required and reports whether there
// are any. A required slot needs at least one item.
func forceRequired(rules []kb.Rule, role string) bool {
	found := false
	for i := range rules {
		if rules[i].Role == role {
			rules[i].Required = true
			rules[i].Count[0] = max(rules[i].Count[0], 1)
			found = true
		}
	}
	return found
}

// addCompanions appends the default slots of the members that always come with
// the group anchor, when role is the anchor of its group and the members are
// neither excluded nor present already.
func addCompanions(k *kb.KB, rules []kb.Rule, role string, excluded map[string]bool) []kb.Rule {
	group, ok := groupOf(rules, role)
	if !ok {
		return rules
	}
	g, _ := k.Group(group)
	if g.Anchor != role {
		return rules
	}
	for _, member := range g.WithAnchorRoles() {
		if excluded[member] || hasRole(rules, member) {
			continue
		}
		def, _ := k.DefaultRule(member)
		rules = append(rules, def)
	}
	return rules
}

// groupOf returns the group of the first rule of role.
func groupOf(rules []kb.Rule, role string) (string, bool) {
	for _, r := range rules {
		if r.Role == role {
			return r.Group, true
		}
	}
	return "", false
}

func hasRole(rules []kb.Rule, role string) bool {
	_, ok := groupOf(rules, role)
	return ok
}

// buildSlots converts rules to slots and fills their place options. Dropping a
// slot can strand the options of another slot that referred to its role, so
// the pass repeats until nothing changes.
func buildSlots(k *kb.KB, rules []kb.Rule) ([]model.Slot, error) {
	for {
		present := map[string]bool{}
		for _, r := range rules {
			present[r.Role] = true
		}
		slots := make([]model.Slot, 0, len(rules))
		kept := make([]kb.Rule, 0, len(rules))
		for _, r := range rules {
			place := placeOptions(k, r, present)
			if len(place) == 0 {
				if r.Required {
					return nil, fmt.Errorf("program: required slot %s has no place option: the roles it refers to are absent", r.ID)
				}
				continue
			}
			slots = append(slots, newSlot(r, place))
			kept = append(kept, r)
		}
		if len(kept) == len(rules) {
			return slots, nil
		}
		rules = kept
	}
}

// placeOptions returns the options of the rule's role in its group whose
// reference role is present in the program.
func placeOptions(k *kb.KB, r kb.Rule, present map[string]bool) []model.PlaceOption {
	all, _ := k.PlaceOptions(r.Group, r.Role) // kb guarantees the role is a member of the group
	var out []model.PlaceOption
	for _, o := range all {
		if o.Kind == model.AttachWall || present[o.RefRole] {
			out = append(out, o)
		}
	}
	return out
}

func newSlot(r kb.Rule, place []model.PlaceOption) model.Slot {
	return model.Slot{
		ID:       r.ID,
		Role:     r.Role,
		Group:    r.Group,
		Anchor:   r.Anchor,
		Required: r.Required,
		Utility:  r.Utility,
		CountMin: r.Count[0],
		CountMax: r.Count[1],
		Types:    append([]string(nil), r.Types...),
		Place:    place,
	}
}

func roleSet(roles []string) map[string]bool {
	set := make(map[string]bool, len(roles))
	for _, r := range roles {
		set[r] = true
	}
	return set
}
