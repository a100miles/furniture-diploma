package solve

// Search finds valid structures for the input: Design Graphs whose nodes are
// size envelopes with an attachment and a derived pose, every one of which
// passes the validator (spec/solver.md, section 5).
//
// It returns an error for an input it cannot work with: a room that is not
// normalized and rectilinear, an envelope with types the knowledge base does
// not know, or locked nodes that are inconsistent or already break a rule. A
// room in which nothing fits is not an error: the result then has no
// structures and says why in Unplaced.
func Search(in Input, opt Options) (Result, error) {
	p, err := newProblem(in, opt)
	if err != nil {
		return Result{}, err
	}
	return p.run()
}

func (p *problem) run() (Result, error) {
	leaves := p.beam(p.fixed, p.mainDecisions(), p.opt.Beam)
	p.stats.Leaves = len(leaves)
	pl := newPool()
	for _, leaf := range leaves {
		f, ok, repaired, err := p.settle(leaf.items)
		if err != nil {
			return Result{}, err
		}
		if !ok {
			continue
		}
		p.stats.ValidLeaves++
		if repaired {
			p.stats.Repaired++
		}
		pl.add(f)
	}
	if !p.opt.NoLNS {
		if err := p.improve(pl); err != nil {
			return Result{}, err
		}
	}
	res := Result{Stats: p.stats}
	for _, f := range pl.ranked() {
		res.Structures = append(res.Structures, f.structure)
	}
	if len(res.Structures) == 0 {
		res.Unplaced = p.diagnose()
	}
	return res, nil
}

// mainDecisions are the instances the locked nodes leave open.
func (p *problem) mainDecisions() []decision {
	return p.decisions(func(slot int) int { return p.fixedCount[slot] })
}
