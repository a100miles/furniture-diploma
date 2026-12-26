package bench

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/a100miles/furniture-diploma/core/internal/designer/catalog"
	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
)

// Options of a benchmark run.
type Options struct {
	RoomsPath   string
	CatalogPath string
	OutDir      string
	Workers     int      // 0 means one per CPU
	Only        []Method // empty means all methods
	Limit       int      // run only the first Limit rooms; 0 means all
	Log         io.Writer
}

// Output file names.
const (
	CSVFile         = "results.csv"
	SummaryFile     = "summary.md"
	CompletenessSVG = "completeness.svg"
	PointsSVG       = "points.svg"
)

// task is one method on one case.
type task struct {
	c Case
	m Method
}

// Run runs the benchmark and writes its outputs to the output directory.
func Run(opt Options) error {
	rooms, err := LoadRooms(opt.RoomsPath)
	if err != nil {
		return err
	}
	if opt.Limit > 0 && opt.Limit < len(rooms.Rooms) {
		rooms.Rooms = rooms.Rooms[:opt.Limit]
	}
	products, err := catalog.LoadProducts(opt.CatalogPath)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(opt.CatalogPath)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	knowledge, err := kb.Default()
	if err != nil {
		return err
	}
	env := NewEnv(knowledge, products)
	cases, err := env.Cases(rooms.Rooms)
	if err != nil {
		return err
	}
	methods := selectMethods(opt.Only)
	tasks := tasksOf(cases, methods)
	logf(opt.Log, "%d rooms, %d cases, %d runs\n", len(rooms.Rooms), len(cases), len(tasks))

	rows := env.runAll(tasks, workerCount(opt.Workers), opt.Log)
	sortRows(rows)

	rep := Report{
		Rooms: rooms.Rooms, Cases: cases, Rows: rows, CatalogFile: filepath.Base(opt.CatalogPath),
		CatalogSHA: hex.EncodeToString(sum[:]), Products: len(products),
		Machine: fmt.Sprintf("%d logical CPUs, %s, %s/%s", runtime.NumCPU(), runtime.Version(), runtime.GOOS, runtime.GOARCH),
	}
	if slices.Contains(methods, Joint) {
		logf(opt.Log, "timing pass: %d sequential joint runs\n", len(cases))
		rep.Timing = env.timeJoint(cases)
	}
	return write(opt.OutDir, rep)
}

// selectMethods returns the requested methods in canonical order, all of them
// when none is requested.
func selectMethods(only []Method) []Method {
	if len(only) == 0 {
		return AllMethods
	}
	var out []Method
	for _, m := range AllMethods {
		if slices.Contains(only, m) {
			out = append(out, m)
		}
	}
	return out
}

// tasksOf lists the runs: every method on every case, random only at its level.
func tasksOf(cases []Case, methods []Method) []task {
	var out []task
	for _, c := range cases {
		for _, m := range methods {
			if m != Random || c.Level.Name == LevelRandom {
				out = append(out, task{c, m})
			}
		}
	}
	return out
}

func workerCount(n int) int {
	if n > 0 {
		return n
	}
	return runtime.NumCPU()
}

// runAll runs the tasks on a pool of workers. Every call of the engine builds
// its own scorer, so the workers share only the read-only environment.
func (e *Env) runAll(tasks []task, workers int, log io.Writer) []Row {
	rows := make([]Row, len(tasks))
	next := make(chan int)
	var wg sync.WaitGroup
	var mu sync.Mutex
	done := 0
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				rows[i] = e.RunCase(tasks[i].c, tasks[i].m)
				mu.Lock()
				done++
				if done%100 == 0 {
					logf(log, "%d / %d runs\n", done, len(tasks))
				}
				mu.Unlock()
			}
		}()
	}
	for i := range tasks {
		next <- i
	}
	close(next)
	wg.Wait()
	return rows
}

// RunCase runs one method on one case and measures it. A failure is kept in
// the row (Err), never dropped: an error of the engine and a panic both give a
// row without proposals.
func (e *Env) RunCase(c Case, m Method) (row Row) {
	defer func() {
		if r := recover(); r != nil {
			row = c.row(m)
			row.Err = fmt.Sprintf("panic: %v", r)
		}
	}()
	out, err := e.Design(m, c)
	if err == nil && m == Random {
		row, err = e.MeasureRandom(c, out)
	} else if err == nil {
		row, err = e.Measure(c, m, out)
	}
	if err != nil {
		if row.Room == "" {
			row = c.row(m)
		}
		row.Err = err.Error()
	}
	return row
}

// sortRows puts the rows in canonical order: room, level, method.
func sortRows(rows []Row) {
	rank := func(m Method) int { return slices.Index(AllMethods, m) }
	slices.SortStableFunc(rows, func(a, b Row) int {
		switch {
		case a.RoomIdx != b.RoomIdx:
			return a.RoomIdx - b.RoomIdx
		case a.LevelIdx != b.LevelIdx:
			return a.LevelIdx - b.LevelIdx
		}
		return rank(a.Method) - rank(b.Method)
	})
}

// timeJoint times the joint method on every case, one run after the other so
// that the runs do not compete for the processors.
func (e *Env) timeJoint(cases []Case) []Timing {
	out := make([]Timing, 0, len(cases))
	for _, c := range cases {
		start := time.Now()
		_, err := e.Design(Joint, c)
		elapsed := time.Since(start)
		if err == nil {
			out = append(out, Timing{Room: c.Room.ID, Purpose: c.Room.Brief.Purpose, Level: c.Level.Name, Elapsed: elapsed})
		}
	}
	return out
}

// write writes the four outputs.
func write(dir string, rep Report) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := CSV(rep.Rows)
	if err != nil {
		return err
	}
	files := []struct {
		name string
		data []byte
	}{
		{CSVFile, data},
		{SummaryFile, []byte(rep.Markdown())},
		{CompletenessSVG, []byte(CompletenessChart(rep.Rows).SVG())},
		{PointsSVG, []byte(PointsChart(rep.Rows).SVG())},
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.name), f.data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func logf(w io.Writer, format string, args ...any) {
	if w != nil {
		fmt.Fprintf(w, format, args...)
	}
}
