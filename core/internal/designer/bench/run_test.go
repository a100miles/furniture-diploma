package bench

import (
	"bytes"
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// runInto runs the benchmark on the first rooms of the committed file with
// the synthetic catalogue and returns the output directory.
func runInto(t *testing.T, catalogue string, workers int, only []Method, limit int) string {
	t.Helper()
	out := t.TempDir()
	err := Run(Options{RoomsPath: roomsFile, CatalogPath: catalogue, OutDir: out, Workers: workers, Only: only, Limit: limit})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestCSVDoesNotDependOnTheNumberOfWorkers(t *testing.T) {
	catalogue := writeCatalogue(t, t.TempDir())
	var files [2][]byte
	for i, workers := range []int{1, 8} {
		data, err := os.ReadFile(filepath.Join(runInto(t, catalogue, workers, nil, 1), CSVFile))
		if err != nil {
			t.Fatal(err)
		}
		files[i] = data
	}
	if !bytes.Equal(files[0], files[1]) {
		t.Error("results.csv differs between 1 and 8 workers")
	}
	lines := strings.Split(strings.TrimSpace(string(files[0])), "\n")
	// 1 room x 4 levels x 6 engine methods, plus random at one level.
	if len(lines) != 1+4*6+1 {
		t.Errorf("results.csv has %d lines", len(lines))
	}
	if !strings.HasPrefix(lines[0], "room,group,purpose,level,") || !strings.HasPrefix(lines[1], "bedroom-01,bedroom,bedroom,1.0,") {
		t.Errorf("unexpected head:\n%s\n%s", lines[0], lines[1])
	}
	if !strings.Contains(lines[1], ",joint,") || !strings.Contains(lines[2], ",seq_quality,") {
		t.Errorf("rows are not in canonical order:\n%s\n%s", lines[1], lines[2])
	}
}

func TestRunWritesTheFourOutputs(t *testing.T) {
	out := runInto(t, writeCatalogue(t, t.TempDir()), 2, []Method{Joint, SeqQuality, SeqCheapest, Random}, 2)
	for _, name := range []string{CSVFile, SummaryFile, CompletenessSVG, PointsSVG} {
		data, err := os.ReadFile(filepath.Join(out, name))
		if err != nil || len(data) == 0 {
			t.Fatalf("%s: %v", name, err)
		}
		if strings.HasSuffix(name, ".svg") {
			if err := xml.Unmarshal(data, new(struct{ XMLName xml.Name })); err != nil {
				t.Errorf("%s is not well-formed XML: %v", name, err)
			}
		}
		if strings.Contains(string(data), "—") {
			t.Errorf("%s contains an em dash", name)
		}
	}
	summary, _ := os.ReadFile(filepath.Join(out, SummaryFile))
	for _, want := range []string{"Table 1.", "Table 2a.", "Table 2b.", "Table 3.", "Table 4.", "Table 5.", "Table 6.", "## Observations", "## Threats to validity", "SHA-256", "10^12 KZT"} {
		if !strings.Contains(string(summary), want) {
			t.Errorf("summary.md lacks %q", want)
		}
	}
}

func TestOnlyAndLimit(t *testing.T) {
	out := runInto(t, writeCatalogue(t, t.TempDir()), 2, []Method{SeqCheapest}, 2)
	data, _ := os.ReadFile(filepath.Join(out, CSVFile))
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1+2*4 {
		t.Errorf("-only seq_cheapest -limit 2 gave %d lines", len(lines))
	}
	for _, l := range lines[1:] {
		if !strings.Contains(l, ",seq_cheapest,") {
			t.Errorf("unexpected method in %s", l)
		}
	}
}

func TestRunCaseKeepsAFailureAsARow(t *testing.T) {
	env := testEnv(t)
	c := testCase(rectRoom(4200, 3600), Brief{Purpose: "no-such-purpose", Occupants: 1}, 500000)
	row := env.RunCase(c, Joint)
	if row.Err == "" || row.Proposals != 0 || row.Complete || row.Room != "test-room" || row.Method != Joint {
		t.Errorf("a failed run must stay a row with its error: %+v", row)
	}
	if got := env.RunCase(c, Method("nonsense")); got.Err == "" {
		t.Error("an unknown method must be an error row")
	}
	obs := strings.Join(Observations([]Row{row}, nil), "\n")
	if !strings.Contains(obs, "FINDING: runs that ended in an engine error") {
		t.Errorf("failures must be reported:\n%s", obs)
	}
}
