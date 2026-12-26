package solve

import (
	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// Defaults of Options (spec/solver.md, section 5).
const (
	DefaultBeam     = 48
	DefaultNicheCap = 6
	DefaultLNSTop   = 6
	DefaultLNSIters = 60
	DefaultSeed     = 1
)

// lnsBeam is the beam width of the re-insertion step of the large
// neighbourhood search (section 5, step 6).
const lnsBeam = 8

// maxRepairs is the number of nodes repair may remove from one leaf
// (section 5, step 5).
const maxRepairs = 3

// Options tune the search. A zero field means its default.
type Options struct {
	Beam     int // states kept per decision level
	NicheCap int // states kept per signature and level
	LNSTop   int // leaves improved by the large neighbourhood search
	LNSIters int // improvement attempts per leaf
	// NoLNS switches the large neighbourhood search off. The zero value keeps
	// it on, so the other fields keep their meaning "zero is the default".
	NoLNS bool
	// Seed seeds the generator of the large neighbourhood search.
	Seed int64
	// Validator holds the numeric parameters of the hard rules; the zero value
	// means the defaults of spec/validator.md.
	Validator model.ValidatorConfig
}

func (o Options) withDefaults() Options {
	if o.Beam <= 0 {
		o.Beam = DefaultBeam
	}
	if o.NicheCap <= 0 {
		o.NicheCap = DefaultNicheCap
	}
	if o.LNSTop <= 0 {
		o.LNSTop = DefaultLNSTop
	}
	if o.LNSIters <= 0 {
		o.LNSIters = DefaultLNSIters
	}
	if o.Seed == 0 {
		o.Seed = DefaultSeed
	}
	o.Validator = o.Validator.WithDefaults()
	return o
}

// Input is everything the search needs.
type Input struct {
	Room      model.Room                  // normalized, rectilinear
	Brief     model.Brief                 // BudgetKZT <= 0 means no limit
	Slots     []model.Slot                // from program.Synthesize
	Envelopes map[string][]model.Envelope // per slot id, as returned by catalog.BuildEnvelopes (Types filled)
	KB        *kb.KB
	// Fixed are locked nodes: posed, with Slot, Role and Types set. They keep
	// their ids and occupy the first instances of their slot.
	Fixed []model.Node
	// Score rates a graph, higher is better. It is called on partial and on
	// complete graphs. The search passes a graph whose Nodes slice it reuses
	// between calls, so Score must not keep the graph or its nodes.
	Score func(g *model.Graph) float64
}

// Structure is a valid Design Graph without products.
type Structure struct {
	// Graph has Room, Brief and Slots of the input and one node per placed
	// instance, ordered by slot and instance. Nodes carry Slot, Role, Envelope,
	// Types, DimsMM (the envelope's), Attach and the derived Pose; Product is
	// empty.
	Graph      model.Graph
	Score      float64
	Signature  string // which wall each anchor slot instance is attached to
	MinCostKZT int    // sum of the minimum prices of the envelopes
}

// Unplaced explains why a required slot is missing from the result.
type Unplaced struct {
	SlotID string
	Reason string // one of the Reason constants
}

// Reasons of Unplaced (spec/solver.md, section 5, step 7).
const (
	ReasonNoEnvelope       = "no_envelope"        // the shortlist has no envelope
	ReasonNoLocalCandidate = "no_local_candidate" // nothing passes H1-H5 even in an empty room
	ReasonBudget           = "budget"             // the required slots together cost more than the budget
	ReasonCrowded          = "crowded"            // fits an empty room but is in no complete structure
)

// Stats counts the work of a search.
type Stats struct {
	Expanded     int // states expanded
	LocallyValid int // candidates that passed H1-H5
	Leaves       int // states left after the last decision of the main beam
	ValidLeaves  int // leaves that passed the validator, after repair
	Repaired     int // leaves that needed repair and passed afterwards
	LNSAccepted  int // improvements found by the large neighbourhood search
}

// Result is the outcome of a search. Structures are best first. Unplaced
// lists the required slots that no structure could place; it is empty
// whenever Structures is not.
type Result struct {
	Structures []Structure
	Unplaced   []Unplaced
	Stats      Stats
}
