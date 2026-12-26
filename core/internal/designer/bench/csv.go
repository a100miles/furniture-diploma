package bench

import (
	"bytes"
	"encoding/csv"
	"strconv"
)

// csvHeader is the header of results.csv. The columns after "error" belong to
// one kind of method: bundle_* to the sequential ones, rnd_* to random.
var csvHeader = []string{
	"room", "group", "purpose", "level", "cmin_kzt", "cmin_rounded_kzt", "budget_kzt", "method",
	"proposals", "complete", "valid",
	"points", "function", "comfort", "design", "style_value", "utility", "items", "total_kzt",
	"diversity", "rejected_after_assignment", "structures", "assigned",
	"expanded", "locally_valid", "leaves", "valid_leaves", "repaired", "lns_accepted",
	"first_violation", "error",
	"bundle_kzt", "bundle_dropped", "bundle_feasible",
	"rnd_layouts", "rnd_violation_share", "rnd_complete_share", "rnd_valid_share", "rnd_items_mean", "rnd_points_mean", "rnd_base_items", "rnd_base_points",
}

// CSV renders the rows as results.csv. The rows must already be in canonical
// order; the bytes depend on nothing else.
func CSV(rows []Row) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write(csvHeader); err != nil {
		return nil, err
	}
	for _, r := range rows {
		if err := w.Write(r.fields()); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

// fields are the cells of the row in the order of csvHeader.
func (r Row) fields() []string {
	f := []string{
		r.Room, r.Group, r.Purpose, r.Level, itoa(r.CMinKZT), itoa(r.PackedKZT), itoa(r.BudgetKZT), string(r.Method),
		itoa(r.Proposals), flag(r.Complete), flag(r.Valid),
		itoa(r.Points), ftoa(r.Function), ftoa(r.Comfort), ftoa(r.Design), ftoa(r.StyleValue), ftoa(r.Utility), itoa(r.Items), itoa(r.TotalKZT),
		ftoa(r.Diversity), itoa(r.Rejected), itoa(r.Structures), itoa(r.Assigned),
		itoa(r.Search.Expanded), itoa(r.Search.LocallyValid), itoa(r.Search.Leaves), itoa(r.Search.ValidLeaves), itoa(r.Search.Repaired), itoa(r.Search.LNSAccepted),
		r.Violation, r.Err,
	}
	if b := r.Bundle; b != nil {
		f = append(f, itoa(b.KZT), itoa(b.Dropped), flag(b.Feasible))
	} else {
		f = append(f, "", "", "")
	}
	if s := r.Rnd; s != nil {
		f = append(f, itoa(s.Layouts), ftoa(s.ViolationShare), ftoa(s.CompleteShare), ftoa(s.ValidShare), ftoa(s.ItemsMean), ftoa(s.PointsMean), itoa(s.BaseItems), ftoa(s.BasePoints))
	} else {
		f = append(f, "", "", "", "", "", "", "", "")
	}
	return f
}

func itoa(n int) string { return strconv.Itoa(n) }

// ftoa prints four decimals, so that the bytes do not depend on the platform.
func ftoa(x float64) string { return strconv.FormatFloat(x, 'f', 4, 64) }

func flag(b bool) string {
	if b {
		return "1"
	}
	return "0"
}
