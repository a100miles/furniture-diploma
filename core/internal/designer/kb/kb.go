// Package kb is the declarative knowledge base of the designer engine: design
// knowledge (placement profiles, functional groups, furniture programs,
// ergonomic numbers, soft relations, objective weights) kept as YAML data, not
// code. See docs/ai-designer/system-design.md, section 5.
//
// Loading is strict. Unknown YAML fields, dangling references and out-of-range
// numbers are errors that name the file and the offending key, so a typo in a
// data file never turns into silently different behaviour.
package kb

import (
	"embed"
	"fmt"
	"io"
	"io/fs"
	"sort"

	"gopkg.in/yaml.v3"
)

//go:embed data/*.yaml
var embedded embed.FS

// File names inside a knowledge base directory.
const (
	fileTypes      = "types.yaml"
	fileGroups     = "groups.yaml"
	filePrograms   = "programs.yaml"
	fileErgonomics = "ergonomics.yaml"
	fileRelations  = "relations.yaml"
	fileWeights    = "weights.yaml"
)

// schemaVersion is the only supported value of the top-level "version" key.
const schemaVersion = 1

// KB is the typed knowledge base. It is read-only after loading: values
// returned by its accessors must not be modified, except where the accessor
// says it returns a copy.
type KB struct {
	roles    []string
	roleSet  map[string]bool
	taxonomy map[string]string // type id -> role, "" when the type has no role
	profiles map[string]TypeProfile

	groups map[string]Group

	activities map[string]bool
	programs   map[string]Program
	defaults   map[string]Rule

	constants []Constant
	relations []Relation
	weights   map[string]Weights
}

// Default loads the knowledge base embedded in the binary.
func Default() (*KB, error) {
	data, err := fs.Sub(embedded, "data")
	if err != nil {
		return nil, err
	}
	return LoadFS(data)
}

// LoadFS loads and validates a knowledge base directory. It exists for tests
// and for overriding the embedded data.
func LoadFS(fsys fs.FS) (*KB, error) {
	var (
		td typesDoc
		gd groupsDoc
		pd programsDoc
		ed ergonomicsDoc
		rd relationsDoc
		wd weightsDoc
	)
	docs := []struct {
		file    string
		out     any
		version *int
	}{
		{fileTypes, &td, &td.Version},
		{fileGroups, &gd, &gd.Version},
		{filePrograms, &pd, &pd.Version},
		{fileErgonomics, &ed, &ed.Version},
		{fileRelations, &rd, &rd.Version},
		{fileWeights, &wd, &wd.Version},
	}
	for _, d := range docs {
		if err := decode(fsys, d.file, d.out); err != nil {
			return nil, err
		}
		if *d.version != schemaVersion {
			return nil, fail(d.file, "version", "want %d, got %d", schemaVersion, *d.version)
		}
	}

	k := &KB{}
	steps := []func() error{
		func() error { return k.buildTypes(td) },
		func() error { return k.buildGroups(gd) },
		func() error { return k.buildPrograms(pd) },
		func() error { return k.buildErgonomics(ed) },
		func() error { return k.buildRelations(rd) },
		func() error { return k.buildWeights(wd) },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return nil, err
		}
	}
	return k, nil
}

// decode reads one YAML file into out, rejecting unknown fields.
func decode(fsys fs.FS, name string, out any) error {
	f, err := fsys.Open(name)
	if err != nil {
		return fmt.Errorf("kb: %w", err)
	}
	defer f.Close()
	dec := yaml.NewDecoder(f)
	dec.KnownFields(true)
	if err := dec.Decode(out); err != nil {
		if err == io.EOF {
			return fail(name, "", "file is empty")
		}
		return fmt.Errorf("kb: %s: %w", name, err)
	}
	return nil
}

// fail builds a load error that names the file and the offending key.
func fail(file, key, format string, args ...any) error {
	msg := fmt.Sprintf(format, args...)
	if key == "" {
		return fmt.Errorf("kb: %s: %s", file, msg)
	}
	return fmt.Errorf("kb: %s: %s: %s", file, key, msg)
}

// fmtIndex builds the key of element i of a list, as in "zones[0]".
func fmtIndex(key string, i int) string { return fmt.Sprintf("%s[%d]", key, i) }

// sortedKeys returns the keys of m in ascending order, so that loading and
// error reporting do not depend on map iteration order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// Roles returns the roles furniture programs may use, in file order. The
// caller owns the returned slice.
func (k *KB) Roles() []string { return append([]string(nil), k.roles...) }

// HasRole reports whether role is a known role.
func (k *KB) HasRole(role string) bool { return k.roleSet[role] }

// RoleOf returns the role a type fills. It reports false for an unknown type
// and for a type that has no role (kept in the catalogue, never used).
func (k *KB) RoleOf(typeID string) (string, bool) {
	role := k.taxonomy[typeID]
	return role, role != ""
}

// TypesOfRole returns the ids of the types that fill role, sorted.
func (k *KB) TypesOfRole(role string) []string {
	var ids []string
	for id, r := range k.taxonomy {
		if r == role {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}
