package model

// ---------- Room ----------

// Room is one room: a floor polygon with vertical walls.
type Room struct {
	Polygon   []Vec      `json:"polygon_mm"`
	HeightMM  int        `json:"height_mm"`
	Openings  []Opening  `json:"openings,omitempty"`
	Obstacles []Obstacle `json:"obstacles,omitempty"`
}

const (
	OpeningDoor   = "door"
	OpeningWindow = "window"
)

// Opening is a door or a window in a wall. OffsetMM is the distance along the
// wall from vertex `Wall` to the centre of the opening.
type Opening struct {
	Kind     string `json:"kind"`                // "door" | "window"
	Wall     int    `json:"wall"`                // wall index
	OffsetMM int    `json:"offset_mm"`           // centre of the opening along the wall
	WidthMM  int    `json:"width_mm"`            //
	HeightMM int    `json:"height_mm,omitempty"` // door leaf or window height; door default 2000
	SillMM   int    `json:"sill_mm,omitempty"`   // window only: height of the sill above the floor
	Hinge    string `json:"hinge,omitempty"`     // door only: "start" | "end" (informative in v1)
	Opens    string `json:"opens,omitempty"`     // door only: "in" (default) | "out" | "none"
}

// Obstacle is a fixed element (column, radiator, built-in) as a world rectangle
// with a vertical extent.
type Obstacle struct {
	ID       string `json:"id"`
	Rect     Rect   `json:"rect_mm"`
	BottomMM int    `json:"bottom_mm"`
	TopMM    int    `json:"top_mm"`
	// Walkable marks an area that must stay free of furniture but does not stop
	// a person or a use zone, such as the space in front of a kitchen.
	Walkable bool `json:"walkable,omitempty"`
}

// ---------- Brief ----------

// Brief is what the user wants from the room.
type Brief struct {
	Purpose    string   `json:"purpose"` // "bedroom" | "living_room" | "office" | ...
	Occupants  int      `json:"occupants,omitempty"`
	Activities []string `json:"activities,omitempty"` // e.g. "sleep", "work", "tv", "reading", "guests"
	Styles     []string `json:"styles,omitempty"`
	BudgetKZT  int      `json:"budget_kzt"`
	Require    []string `json:"require,omitempty"` // roles that must be present
	// Limit caps the number of items per role; it never goes below what the
	// program requires.
	Limit map[string]int `json:"limit,omitempty"`
	// Near is where the user wants the items of a role: a point on the floor.
	// It is a wish, never stronger than a hard rule.
	Near    map[string]Vec `json:"near,omitempty"`
	Exclude []string       `json:"exclude,omitempty"` // roles that must not be present
}

// ---------- Placement profile ----------

// Zone is a rectangle attached to one side of an item that must stay free of
// other bodies (rule H5), except bodies whose role is listed in Companions.
// Zones that share a non-empty AnyOf key form a group: the group is satisfied
// when at least one of its zones is satisfied.
type Zone struct {
	Side       string   `json:"side"` // front | back | left | right
	DepthMM    int      `json:"depth_mm"`
	Companions []string `json:"companions,omitempty"`
	AnyOf      string   `json:"any_of,omitempty"`
}

// AccessZone is a place where a person stands to use the item (rule H6).
// An item is accessible when any one of its access zones can be reached.
type AccessZone struct {
	Side    string `json:"side"`
	DepthMM int    `json:"depth_mm"`
}

// ---------- Catalogue ----------

const (
	ShapeRect = "rect"
	ShapeL    = "L"
)

// Shape is the footprint of a product in its local frame. For "rect" the
// footprint is the bounding box and Rects is empty. For "L" Rects holds two
// rectangles inside the bounding box, given with the chaise on the right
// (local +x); Chaise says whether the real product is "left", "right" or
// "either" (reversible), and Node.Mirror selects the mirrored variant.
type Shape struct {
	Kind   string `json:"kind"`
	Rects  []Rect `json:"rects_mm,omitempty"`
	Chaise string `json:"chaise,omitempty"`
}

// Product is one enriched catalogue item (spec/schemas/product.schema.json).
type Product struct {
	ID             string             `json:"id"` // "<store>-<external_id>"
	Store          string             `json:"store"`
	ExternalID     string             `json:"external_id"`
	Name           string             `json:"name"`
	URL            string             `json:"url,omitempty"`
	ImageURLs      []string           `json:"image_urls,omitempty"`
	Category       string             `json:"category"`        // store-level category from the parser
	SourceCategory string             `json:"source_category"` // the store's own category name
	Type           string             `json:"type"`            // id from spec/taxonomy.json
	Role           string             `json:"role"`            // role the type fills; "" when not usable
	DimsMM         [3]int             `json:"dims_mm"`         // width (along the wall), depth, height
	PriceKZT       int                `json:"price_kzt"`
	ColorName      string             `json:"color_name,omitempty"`
	ColorHex       string             `json:"color_hex,omitempty"`
	Material       string             `json:"material,omitempty"`
	FamilyID       string             `json:"family_id"`
	Shape          Shape              `json:"shape"`
	BottomMM       int                `json:"bottom_mm"` // 0 for floor-standing items
	Flags          []string           `json:"flags,omitempty"`
	Confidence     map[string]float64 `json:"confidence,omitempty"`
	ScrapedAt      string             `json:"scraped_at,omitempty"`
}

// Candidate is a product shortlisted for a slot with its score for the brief.
type Candidate struct {
	Product Product   `json:"product"`
	Unary   float64   `json:"unary"`          // [0, 1], higher is better
	Attr    []float32 `json:"attr,omitempty"` // compact style vector used for coherence
}

// Envelope is a size class of a slot: every member product fits inside Dims.
type Envelope struct {
	ID          string  `json:"id"`
	SlotID      string  `json:"slot_id"`
	DimsMM      [3]int  `json:"dims_mm"`
	ShapeKind   string  `json:"shape_kind"`
	MinPriceKZT int     `json:"min_price_kzt"`
	BestUnary   float64 `json:"best_unary"`
	Members     []int   `json:"members"` // indices into the slot's candidate list
	// Types lists the distinct product types of the members, ascending. A node
	// placed as this envelope must satisfy the placement profile of every one.
	Types []string `json:"types,omitempty"`
}

// ---------- Design Graph ----------

// PlaceOption is one allowed way to attach the items of a slot.
type PlaceOption struct {
	Kind    string   `json:"kind"`               // wall | beside | front_of | opposite
	RefRole string   `json:"ref_role,omitempty"` // role of the reference item for relative kinds
	Sides   []string `json:"sides,omitempty"`    // beside: allowed sides
	Align   string   `json:"align,omitempty"`    // beside: back | front | center
	GapMM   [2]int   `json:"gap_mm,omitempty"`   // allowed gap range [min, max]
	Facing  string   `json:"facing,omitempty"`   // front_of: ref | same
	Prefer  []string `json:"prefer,omitempty"`   // snap preferences, e.g. wall_center, corner, near_window
}

// Slot is one line of the furniture program: a role the room should contain.
type Slot struct {
	ID       string        `json:"id"`
	Role     string        `json:"role"`
	Group    string        `json:"group,omitempty"`
	Anchor   bool          `json:"anchor,omitempty"` // the item its group is arranged around
	Required bool          `json:"required"`
	Utility  float64       `json:"utility"` // value of filling the slot once, in [0, 1]
	CountMin int           `json:"count_min"`
	CountMax int           `json:"count_max"`
	Types    []string      `json:"types,omitempty"` // allowed product types; empty means any type of the role
	Place    []PlaceOption `json:"place,omitempty"`
}

const (
	AttachWall     = "wall"
	AttachBeside   = "beside"
	AttachFrontOf  = "front_of"
	AttachOpposite = "opposite"
	AttachFree     = "free"
)

// Attachment says how a node is positioned (spec/attachments.md). The pose of
// the node is derived from it. Only the fields of the given Kind are used.
type Attachment struct {
	Kind string `json:"kind"`

	// wall, opposite
	Wall int `json:"wall,omitempty"`
	// wall: reference coordinate along the wall and which part of the item sits on it
	AnchorMM int    `json:"anchor_mm,omitempty"`
	Align    string `json:"align,omitempty"` // wall: start | center | end; beside: back | front | center
	GapMM    int    `json:"gap_mm,omitempty"`
	Snap     string `json:"snap,omitempty"` // reason label: corner_start, corner_end, wall_center, window_center, opening_edge, lattice, manual

	// beside, front_of, opposite
	Ref      string `json:"ref,omitempty"`       // node id
	Side     string `json:"side,omitempty"`      // beside: left | right of the reference
	OffsetMM int    `json:"offset_mm,omitempty"` // front_of, opposite: lateral offset
	Facing   string `json:"facing,omitempty"`    // front_of: ref | same

	// free
	XMM    int `json:"x_mm,omitempty"`
	ZMM    int `json:"z_mm,omitempty"`
	RotDeg int `json:"rot_deg,omitempty"`
}

// Lock marks what later solves may not change.
type Lock struct {
	Pose    bool `json:"pose,omitempty"`
	Product bool `json:"product,omitempty"`
}

// Node is one furniture instance in the room.
type Node struct {
	ID      string `json:"id"`
	Slot    string `json:"slot,omitempty"`
	Role    string `json:"role"`
	Product string `json:"product,omitempty"` // product id; empty while only an envelope is placed
	// Envelope is the id of the size class the node was placed as; the product
	// chosen later must fit inside it.
	Envelope string `json:"envelope,omitempty"`
	// Types are the product types the node may be: the envelope's types during
	// the search, exactly one once a product is assigned.
	Types    []string   `json:"types,omitempty"`
	DimsMM   [3]int     `json:"dims_mm"`
	BottomMM int        `json:"bottom_mm,omitempty"`
	Rects    []Rect     `json:"rects_mm,omitempty"` // local footprint; empty means the bounding box
	Mirror   bool       `json:"mirror,omitempty"`   // mirror Rects across the local z axis
	Attach   Attachment `json:"attach"`
	Lock     Lock       `json:"lock,omitempty"`
	Pose     Pose       `json:"pose"`
}

// Graph is the Design Graph: the single representation of a room design.
type Graph struct {
	Room  Room   `json:"room"`
	Brief Brief  `json:"brief"`
	Slots []Slot `json:"slots"`
	Nodes []Node `json:"nodes"`
}

// ---------- Validation ----------

// Body is what the validator sees of a node: geometry and resolved profile.
type Body struct {
	ID             string       `json:"id"`
	Role           string       `json:"role,omitempty"`
	DimsMM         [3]int       `json:"dims_mm"`
	BottomMM       int          `json:"bottom_mm,omitempty"`
	Pose           Pose         `json:"pose"`
	Rects          []Rect       `json:"rects_mm,omitempty"`
	Mirror         bool         `json:"mirror,omitempty"`
	Zones          []Zone       `json:"zones,omitempty"`
	Access         []AccessZone `json:"access,omitempty"`
	PriceKZT       int          `json:"price_kzt,omitempty"`
	ShipsAssembled bool         `json:"ships_assembled,omitempty"`
	Owned          bool         `json:"owned,omitempty"` // already owned: not counted in the budget, no delivery check
}

// LocalRects returns the local footprint of the body: Rects (mirrored when
// Mirror is set) or the bounding box when Rects is empty.
func (b Body) LocalRects() []Rect {
	if len(b.Rects) == 0 {
		return []Rect{BBoxLocal(b.DimsMM[0], b.DimsMM[1])}
	}
	out := make([]Rect, len(b.Rects))
	for i, r := range b.Rects {
		if b.Mirror {
			r = MirrorRect(r)
		}
		out[i] = r
	}
	return out
}

// ValidatorConfig holds the numeric parameters of the hard rules.
type ValidatorConfig struct {
	WalkwayMM     int `json:"walkway_mm"`      // H6 walker width, default 600
	WindowZoneMM  int `json:"window_zone_mm"`  // H4 depth, default 500
	GridMM        int `json:"grid_mm"`         // H6 cell size, default 50
	ClearHeightMM int `json:"clear_height_mm"` // bodies starting above this do not block people, default 2000
	DoorMarginMM  int `json:"door_margin_mm"`  // H8 margin, default 20
	DoorHeightMM  int `json:"door_height_mm"`  // default door height when an opening gives none, default 2000
}

// DefaultValidatorConfig returns the defaults of spec/validator.md.
func DefaultValidatorConfig() ValidatorConfig {
	return ValidatorConfig{WalkwayMM: 600, WindowZoneMM: 500, GridMM: 50, ClearHeightMM: 2000, DoorMarginMM: 20, DoorHeightMM: 2000}
}

// WithDefaults fills zero fields with the defaults.
func (c ValidatorConfig) WithDefaults() ValidatorConfig {
	d := DefaultValidatorConfig()
	if c.WalkwayMM == 0 {
		c.WalkwayMM = d.WalkwayMM
	}
	if c.WindowZoneMM == 0 {
		c.WindowZoneMM = d.WindowZoneMM
	}
	if c.GridMM == 0 {
		c.GridMM = d.GridMM
	}
	if c.ClearHeightMM == 0 {
		c.ClearHeightMM = d.ClearHeightMM
	}
	if c.DoorMarginMM == 0 {
		c.DoorMarginMM = d.DoorMarginMM
	}
	if c.DoorHeightMM == 0 {
		c.DoorHeightMM = d.DoorHeightMM
	}
	return c
}

// ValidationInput is the self-contained input of the validator and the format
// of the conformance fixtures.
type ValidationInput struct {
	Room      Room            `json:"room"`
	Config    ValidatorConfig `json:"config,omitempty"`
	Bodies    []Body          `json:"bodies"`
	BudgetKZT *int            `json:"budget_kzt,omitempty"`
}

const (
	RuleInsideRoom  = "H1"
	RuleNoOverlap   = "H2"
	RuleDoorSwing   = "H3"
	RuleWindowZone  = "H4"
	RuleUseZone     = "H5"
	RuleCirculation = "H6"
	RuleBudget      = "H7"
	RuleDelivery    = "H8"
)

// Violation is one broken hard rule. Nodes holds body ids and, for room
// elements, "door:<opening index>", "window:<opening index>" or
// "obstacle:<id>", sorted ascending.
type Violation struct {
	Rule       string   `json:"rule"`
	Nodes      []string `json:"nodes"`
	MeasuredMM *int     `json:"measured_mm,omitempty"`
	RequiredMM *int     `json:"required_mm,omitempty"`
	Detail     string   `json:"detail,omitempty"`
}
