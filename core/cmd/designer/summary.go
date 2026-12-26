package main

import (
	"fmt"
	"io"
	"sort"
	"strconv"

	"github.com/a100miles/furniture-diploma/core/internal/designer/engine"
)

// printSummary writes a readable account of the response: for each proposal
// its label, points, price, family values, shopping list and facts, then the
// diagnostics and the counters.
func printSummary(w io.Writer, req engine.Request, resp engine.Response) {
	b := req.Room.Bounds()
	fmt.Fprintf(w, "%s, room %d x %d mm, budget %s KZT\n", req.Brief.Purpose, b.X1-b.X0, b.Z1-b.Z0, engine.Money(req.Brief.BudgetKZT))
	if len(resp.Proposals) == 0 {
		fmt.Fprintln(w, "\nNo proposal.")
	}
	for i, p := range resp.Proposals {
		printProposal(w, i+1, p)
	}
	for _, d := range resp.Diagnostics {
		fmt.Fprintf(w, "\ndiagnostic [%s] %s %s\n", d.Reason, d.SlotID, d.Text)
	}
	s := resp.Stats
	fmt.Fprintf(w, "\nstats: %d structures, %d assigned, %d rejected after assignment; search %+v\n",
		s.Structures, s.Assigned, s.RejectedAfterAssignment, s.Search)
}

func printProposal(w io.Writer, n int, p engine.Proposal) {
	status := "complete"
	if !p.Complete {
		status = fmt.Sprintf("missing %v", p.Missing)
	}
	fmt.Fprintf(w, "\nProposal %d: %s - %d points, %s KZT, %s\n", n, p.Label, p.Points, engine.Money(p.TotalKZT), status)
	fmt.Fprintf(w, "  families:%s\n", families(p))
	fmt.Fprintln(w, "  shopping list:")
	for _, it := range p.Items {
		fmt.Fprintf(w, "    %-13s %4s x %4s x %4s cm  %9s KZT  %s\n", it.Role,
			cm(it.DimsMM[0]), cm(it.DimsMM[1]), cm(it.DimsMM[2]), engine.Money(it.PriceKZT), it.Name)
	}
	fmt.Fprintln(w, "  facts:")
	for _, f := range p.Facts {
		fmt.Fprintf(w, "    - %s\n", f.Text)
	}
}

// families lists the family values in name order.
func families(p engine.Proposal) string {
	names := make([]string, 0, len(p.Score.Families))
	for name := range p.Score.Families {
		names = append(names, name)
	}
	sort.Strings(names)
	out := ""
	for _, name := range names {
		out += fmt.Sprintf(" %s %.2f", name, p.Score.Families[name])
	}
	return out
}

func cm(mm int) string { return strconv.FormatFloat(float64(mm)/10, 'f', -1, 64) }
