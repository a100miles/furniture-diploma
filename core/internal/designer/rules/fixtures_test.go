package rules

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

const fixtureDir = "../../../../spec/fixtures/validator"

type fixture struct {
	Name     string                `json:"name"`
	Why      string                `json:"why"`
	Input    model.ValidationInput `json:"input"`
	Expected []model.Violation     `json:"expected"`
}

func loadFixtures(t testing.TB) map[string]fixture {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(fixtureDir, "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures in %s: %v", fixtureDir, err)
	}
	out := map[string]fixture{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		var fx fixture
		if err := dec.Decode(&fx); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		base := strings.TrimSuffix(filepath.Base(f), ".json")
		if fx.Name != base {
			t.Errorf("%s: name %q does not match the file name", f, fx.Name)
		}
		if fx.Why == "" {
			t.Errorf("%s: empty why", f)
		}
		out[base] = fx
	}
	return out
}

// pairs renders violations as the set of "rule nodes" strings that fixtures compare.
func pairs(vs []model.Violation) []string {
	seen := map[string]bool{}
	for _, v := range vs {
		seen[v.Rule+" ["+strings.Join(v.Nodes, ",")+"]"] = true
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func diff(want, got []string) (missing, unexpected []string) {
	in := func(s string, l []string) bool {
		for _, x := range l {
			if x == s {
				return true
			}
		}
		return false
	}
	for _, w := range want {
		if !in(w, got) {
			missing = append(missing, w)
		}
	}
	for _, g := range got {
		if !in(g, want) {
			unexpected = append(unexpected, g)
		}
	}
	return missing, unexpected
}

func TestFixtures(t *testing.T) {
	fixtures := loadFixtures(t)
	if len(fixtures) < 60 {
		t.Errorf("only %d fixtures, want at least 60", len(fixtures))
	}
	for name, fx := range fixtures {
		t.Run(name, func(t *testing.T) {
			got := Validate(fx.Input)
			missing, unexpected := diff(pairs(fx.Expected), pairs(got))
			if len(missing) > 0 || len(unexpected) > 0 {
				t.Errorf("%s\nmissing:    %v\nunexpected: %v\nwhy: %s", name, missing, unexpected, fx.Why)
			}
			for _, e := range fx.Expected {
				if !sort.StringsAreSorted(e.Nodes) {
					t.Errorf("expected nodes %v are not sorted", e.Nodes)
				}
			}
			assertSorted(t, got)
		})
	}
}

// assertSorted checks the output contract: nodes sorted, list sorted by rule
// then by nodes joined with a comma.
func assertSorted(t *testing.T, vs []model.Violation) {
	t.Helper()
	for i, v := range vs {
		if !sort.StringsAreSorted(v.Nodes) {
			t.Errorf("nodes %v are not sorted", v.Nodes)
		}
		if i == 0 {
			continue
		}
		p := vs[i-1]
		if p.Rule > v.Rule || (p.Rule == v.Rule && strings.Join(p.Nodes, ",") > strings.Join(v.Nodes, ",")) {
			t.Errorf("violations out of order: %v before %v", p, v)
		}
	}
}
