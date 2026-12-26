# Arca AI Designer: system design

**Status:** proposal for review, 14 November 2026. Nothing in this document is implemented yet.
**Scope:** one room (multi-room stays out of scope, see `requirements.md` 2.11).
**Relation to earlier notes:** `summary.md` and `council/` are kept as history. This document does not build on them or on the prototype code in `backend/app/`; it starts from the requirements, the interviews and the real catalogue data.

"AI designer" means the part of Arca that turns *a room + a brief + the store catalogue* into *complete, purchasable, valid room designs* and then helps the user refine them.

---

## 1. The problem, stated precisely

**Input**

- `Room`: floor polygon (rectangular or L-shaped), ceiling height, doors, windows, fixed obstacles.
- `Brief`: room purpose, activities and occupants, styles, budget, required and excluded roles, items the user already owns or has locked.
- `Catalogue`: real products with W x D x H, price, colour name, name, 3 photos, store URL. Today 4 084 items from mebel.kz in 10 categories; no style tags, no 3D models, almost no material data.

**Output**

K >= 3 *proposals*. Each proposal is a set of product instances with poses that:

1. passes every hard rule (geometry, door and window zones, use clearances, circulation, budget, delivery fit);
2. contains every required role (completeness, reported separately from validity);
3. is good on soft criteria (function, comfort, design guidelines, style coherence, value);
4. differs from the other proposals in a way the user can name;
5. carries a 0-100 score with a breakdown and explanations that are true.

After that the user edits: lock, swap, cheaper, smaller, remove, add, re-arrange. Each edit must answer in well under a second.

**Why the naive pipeline (recommend a set, then place it) fails.** Four couplings, all visible in the real data:

| # | Coupling | Evidence in the mebel.kz data |
|---|----------|-------------------------------|
| C1 | Which product you pick decides whether the room can be arranged | Sofa widths run from 0.9 m to 4.6 m; 391 of 1 058 sofas are deeper than 1.4 m (corner and modular shapes) |
| C2 | Budget is binding in the normal case, not in an edge case | Median sofa costs 658 000 KZT, more than the 600 000 KZT default budget for the whole room; the cheapest complete living set is 260 000 KZT |
| C3 | Circulation is a global constraint | A 60 cm connected walkway cannot be checked item by item |
| C4 | Style is a property of the set | 4 084 items are only roughly 880 product families (grouping by the first three name tokens); the rest are colour and fabric variants, so "top 3 per category" returns the same sofa three times |

A design that does not solve C1-C4 together produces "did not fit" messages and over-budget bundles, however good its ranking model is.

---

## 2. The architecture in eleven decisions

| # | Decision | Why | Rejected alternative |
|---|----------|-----|----------------------|
| D1 | **One intermediate representation, the Design Graph**: role slots, product instances, and *attachments* between them. Every component reads or writes it. | One contract between "what" (rules, ML, LLM) and "where" (solver). Makes each proposal source swappable and comparable. | Passing item id lists and coordinate lists between separate recommender and layout services. |
| D2 | **Poses are derived, never searched.** An instance stores *how it is attached* ("against wall 2, flush to the left corner", "beside the bed, right side") and the pose is computed from that. | Relations hold by construction, the search space drops from continuous (x, z, angle) per item to a few discrete choices, and swapping a product re-derives the layout for free. Same idea as the relation-defined degrees of freedom in Infinigen Indoors [R5]. | Simulated annealing over raw coordinates (Merrell, Make it Home): jittery results, heavy tuning, no reasons. |
| D3 | **Hard rules live in one place: the validator kernel.** Nothing is returned without passing it. Its behaviour is fixed by shared JSON fixtures that the Go and TypeScript implementations both run. | "100 % valid" becomes true by construction, and client and server cannot drift apart (ADR-4). | Hard rules as heavy penalties inside a score; separate hand-written checks on client and server. |
| D4 | **Selection and placement are solved jointly through size envelopes.** The layout search places *size classes* ("sofa up to 220 x 100"); an exact budgeted assignment then picks real products inside each envelope. | Solves C1 and C2 without searching over thousands of products: 1 058 sofas become about 5 envelopes, each with a known minimum price that gives an admissible budget bound during search. | Top-K products per role inside the layout search (the search space explodes and still misses the cheap and small ones); pick a bundle first, place second. |
| D5 | **Candidate positions are semantic snaps**, not a blind grid: flush to a corner, centred on a wall, centred on the window, next to a placed item, opposite an anchor. A coarse lattice is only a fallback. | Designed rooms are aligned rooms. Every position has a stated reason, which is the explanation. Few candidates, so the search can be near-exhaustive. | Uniform 5-10 cm grid (the prototype): thousands of candidates per item, none with a reason. |
| D6 | **The furniture program is variable.** Optional slots carry a utility; the solver decides how many items the room holds. | A 9 m2 bedroom and a 20 m2 bedroom must not get the same list. Removes "N items did not fit" as an outcome. | Fixed category list per room type. |
| D7 | **One taste vector** in image-text embedding space represents the chosen styles, a free-text wish, a reference photo, and the items the user kept or removed. | One mechanism serves FR-23, FR-26, FR-27, FR-34, FR-36 and FR-37 (classic Rocchio relevance feedback). | Enumerated style tags with a hand-written compatibility table. |
| D8 | **Proposals are a diverse slice of a trade-off front**, named by what each is best at ("most open floor", "most storage", "saves 140 000 KZT"). | Different random seeds give layouts that differ by accident. Users choose between trade-offs, not between seeds. | "Generate N, keep the 3 best scores". |
| D9 | **Explanations are measured facts plus what-if probes.** An LLM may rephrase them, never add to them. | Explanations stay faithful; "why not a bigger bed" is answered by actually trying the bigger bed. | LLM-written rationales. |
| D10 | **LLM and VLM work at the edges only**: offline catalogue enrichment, parsing a free-text brief, editing the program, optional critic. Never coordinates, never product ids, never validity. | Keeps NFR-16 (works with no LLM), cost and latency under control, results reproducible. Matches what 2025-2026 evaluations found: LLMs that place objects directly still miss counts and relations, and pure LLM pipelines can take minutes [R6, R7]. | LLM as the designer (LayoutGPT style), or a mandatory LLM stage. |
| D11 | **Deterministic and anytime.** Search effort is limited in node expansions, not seconds; ties break canonically; randomness is seeded. | The benchmark and every thesis table become reproducible; the same request gives the same proposals. | Wall-clock time limits inside the algorithm. |

---

## 3. System overview

```mermaid
flowchart TB
  subgraph OFF["Offline plane (batch, Python)"]
    P[Store parsers] --> E[Catalogue enrichment<br/>type, shape, sanity, family,<br/>palette, style profile, placement profile]
    E --> DB[(PostgreSQL + pgvector)]
    KB[Knowledge base<br/>YAML: types, groups, relations,<br/>room programs, ergonomics, weights]
  end

  subgraph ON["Online plane"]
    UI[Web client<br/>brief form, 3D editor,<br/>proposal cards] -->|DesignRequest| API[Core API, Go]
    API --> PR
    KB --> PR

    subgraph ENG["Designer engine (pure Go library)"]
      direction TB
      PR[1 Program synthesis] --> CA[2 Candidates and envelopes]
      CA --> SE[3 Structure search<br/>snaps + niched beam + LNS]
      SE --> AS[4 Product assignment<br/>budget knapsack + coherence]
      AS --> PO[5 Polish]
      PO --> VA{{Validator kernel}}
      VA --> SEL[6 Diverse selection]
      SEL --> EX[7 Explain<br/>facts + what-if probes]
    end

    CA <-->|one call per request| ML[ML service, Python<br/>taste shortlist]
    ML --> DB
    PR -.optional.-> LLM[LLM port<br/>brief parse, program edit,<br/>rephrase, critic]
    EX -.optional.-> LLM
    EX -->|Design Graph x K| API
    API --> UI
    UI -. same rules, live .-> VTS[Validator kernel, TS port]
  end
```

Three properties of this shape matter:

- The **engine is a pure library**: `Design(request, ports) -> response`, no HTTP, no database, no clock. It runs as a CLI for benchmarks and inside the core API for users.
- The ML service is asked **once per request** for a shortlist with compact style vectors. If it is down, the catalogue port falls back to "filter by category and price" (NFR-25) and everything else still works.
- The validator is the **only gate** to the outside. Proposal sources may be wrong; outputs may not.

---

## 4. The Design Graph (D1, D2)

```jsonc
{
  "room": { "polygon_mm": [[0,0],[4000,0],[4000,3500],[0,3500]], "height_mm": 2700,
            "openings": [{ "kind": "door", "wall": 2, "offset_mm": 600, "width_mm": 900, "hinge": "start", "opens": "in" },
                         { "kind": "window", "wall": 0, "offset_mm": 2000, "width_mm": 1400, "sill_mm": 850 }],
            "obstacles": [] },
  "brief": { "purpose": "bedroom", "occupants": 2, "activities": ["sleep", "work"],
             "styles": ["scandinavian"], "budget_kzt": 900000, "require": ["desk"], "exclude": [] },
  "slots": [ { "id": "s1", "role": "bed", "group": "sleep", "required": true, "utility": 1.0 },
             { "id": "s2", "role": "nightstand", "group": "sleep", "required": false, "utility": 0.35, "count": [0, 2] } ],
  "nodes": [ { "id": "n1", "slot": "s1", "product": "mebel_kz-368356", "dims_mm": [1600, 2100, 1050],
               "attach": { "kind": "wall", "wall": 0, "snap": "centered_wall" },
               "lock": { "pose": false, "product": false },
               "pose": { "x_mm": 2000, "z_mm": 1050, "rot_deg": 0 } },
             { "id": "n2", "slot": "s2", "product": "mebel_kz-286651", "dims_mm": [450, 400, 500],
               "attach": { "kind": "beside", "ref": "n1", "side": "left", "align": "back", "gap_mm": 20 },
               "pose": { "x_mm": 955, "z_mm": 200, "rot_deg": 0 } } ]
}
```

**Attachment kinds (v1).** Each one is a pose function `pose = f(attach, room, ref pose, dims)`.

| Kind | Meaning | Free parameters | Typical user |
|------|---------|-----------------|--------------|
| `wall` | Back to a wall, front into the room | position along the wall: a snap or an explicit `t_mm` | bed, sofa, wardrobe, desk, TV stand, shelving |
| `beside` | Next to a reference item, same orientation, aligned by back, front or centre | side, gap | nightstand, second wardrobe, armchair beside sofa |
| `front_of` | In front of a reference item, facing it or facing the same way | gap, lateral offset | coffee table, office chair, ottoman |
| `opposite` | On the wall the reference item faces, aligned to its axis | which wall, lateral offset | TV stand opposite sofa |
| `free` | Absolute pose | x, z, rotation | items the user dragged; free-standing pieces |
| `under`, `on_top`, `wall_above` | Reserved for the textile, lighting and decor layers | - | rug, lamp, picture |

Attachments form a tree rooted at the room, so poses are evaluated in topological order and changing one node's product or snap re-derives only its subtree. `snap` values (`flush_start`, `flush_end`, `centered_wall`, `centered_on:<feature>`, `aligned:<node>`, `lattice`, `manual`) are stored because they are the reason for the position.

**Conventions.** Integer millimetres for all lengths and integer degrees for rotation (the catalogue stays in cm, x10 on load). Integers remove epsilon bugs and let Go and TypeScript agree exactly. Rotation 0 means the front faces +z, as in three.js `rotation.y`. Instance ids are stable across save and load, so two nightstands of the same product are two nodes.

**What the user edits.** Dragging an item in the 3D editor sets `attach.kind = "free"`; if the drop is within snapping tolerance of a wall or a neighbour the client re-infers `wall` or `beside`, so relations survive manual editing.

---

## 5. Knowledge base: design knowledge as data (NFR-26, FR-30, FR-54)

Versioned YAML, validated against JSON Schema at load, editable from the admin panel later. No design rule is hard-coded in the solver.

| File | Content |
|------|---------|
| `types.yaml` | Product type taxonomy (finer than store categories) and the **placement profile** of each type: footprint shape, front side, wall affinity (required, preferred, free), use zones with depths, mount height range, whether it ships assembled (delivery check), access rule. |
| `groups.yaml` | Functional groups: `sleep` (bed anchor + nightstands), `lounge` (sofa anchor + coffee table + TV stand + armchairs), `work` (desk anchor + chair), `storage`. For each dependent: allowed attachments and parameter ranges. |
| `relations.yaml` | Soft relations with target ranges and their source: viewing distance, conversation distance, daylight on the desk, symmetry, and so on. |
| `programs.yaml` | Per room purpose: slots, required or optional, utility, count as a function of floor area, occupants and activities; budget share priors. |
| `ergonomics.yaml` | The numbers: walkway 600 mm minimum and 800 mm preferred, bed side access 600, wardrobe front 900 hinged and 600 sliding, desk chair zone 800, sofa to table 400-450, window zone 500. Each with a literature source (Panero and Zelnik; Neufert) so the thesis can cite it. |
| `weights.yaml` | Objective weights per room purpose and per proposal strategy. |

A use zone is a rectangle attached to an item that must stay free of other bodies, except declared *companions* (the chair may stand in the desk's chair zone; the coffee table in the sofa's leg zone). Use zones may overlap each other, because shared walking space is normal.

---

## 6. Catalogue enrichment (offline)

The store data is not usable by a designer as it is. Enrichment is a batch job after each parser run; results are stored next to the item, with a confidence and a `needs_review` flag. It is the only place where a VLM is worth its cost: run once per product family, cached, auditable.

| Step | Output | Method | Finding that motivates it |
|------|--------|--------|---------------------------|
| Type | `sofa.straight`, `sofa.corner`, `sofa.modular`, `wardrobe.sliding`, `nightstand.wall_hung`, `console`, ... | Rules on `source_category` and name keywords first; VLM only for the remainder | "Desks" include wall consoles 17-21 cm high; "TV stands" and "desks" include dressers; 212 corner and 318 modular sofas hide in "sofa" |
| Sanity | corrected or flagged dimensions | Per-type plausible ranges; swap detection | "Straight sofa" recorded as 87 x 160 cm (width and depth swapped) |
| Shape | rectangle, or L-shape as two rectangles with chaise side `left`, `right` or `either` | From type, name ("угол левый") and W x D; falls back to the bounding box when unsure | 37 % of sofas are deeper than 1.4 m, so a plain rectangle wastes or misstates their floor area |
| Family | `family_id`, variant attributes | Name minus colour and fabric tokens, same dimensions | Roughly 880 families for 4 084 items; needed for diversity and for "same collection" bonuses |
| Placement profile | per-item overrides of the type profile | From type and attributes | Sliding versus hinged doors change the clearance from 600 to 900 mm; 55 nightstands are wall-hung |
| Palette | 1-3 dominant colours in CIELAB with weights | Pixel clustering on the product photo with the uniform store background removed | The store colour name is coarse: 1 352 items are just "beige" |
| Style profile | embedding, style probabilities, about 40 interpretable attribute scores | Multilingual image-text encoder (SigLIP 2 or jina-clip-v2, to be chosen by a small labelled test [R8, R9]) | No style tags exist; keyword guessing from names is not a ground truth |

The attribute scores deserve one more sentence. Raw image embeddings mostly encode *category* (a sofa is far from a table whatever the style), so they cannot measure cross-category compatibility. Scoring each photo against a fixed bank of attribute prompts (light wood, dark wood, metal frame, velvet, boucle, rounded, ornate, minimal, warm, cool, ...) gives a vector that is comparable across categories and readable by humans, which also feeds explanations ("light oak and beige textile, like your bed").

---

## 7. Taste model (D7)

- **Taste vector** `t = normalize( sum of w_i * e_i )` over: style prototypes (prompt ensemble plus the centroid of a few hand-picked exemplar products per style), the free-text wish, a reference photo, kept or locked items (positive), removed items (negative).
- **Unary score** of a product for a slot: taste similarity, attribute match, size suitability for its envelope, data quality.
- **Set coherence**: mean pairwise similarity of attribute vectors, palette harmony in CIELAB (shared neutrals plus at most one or two accents), a bonus for the same family or collection.
- **Feedback** (FR-37): each keep, swap and remove updates `t` for the session and is logged for later evaluation.

Interface to the engine, one call: `POST /taste/shortlist {brief, taste inputs, slots with hard filters}` returns, per slot, up to about 60 family-collapsed products, stratified by size and price tier so that small and cheap options are always present, each with a unary score, an attribute vector and a palette. The engine computes coherence itself from these compact vectors, so there are no further calls during search.

---

## 8. Geometry kernel and validator (D3)

**Model.** 2.5D: every body is a footprint (rectangle or union of two rectangles) plus a vertical interval. Two bodies collide when footprints intersect *and* vertical intervals intersect. That is enough for a shelf above a desk or a wall-hung nightstand today and for wall decor later, without a 3D engine. Arbitrary rotation is supported in the validator (convex polygons, separating axis test) because the editor allows it; the solver emits cardinal orientations in v1.

**Hard rules.** Each returns `Violation {rule, nodes, measured, required}`.

| Rule | Statement | Requirement |
|------|-----------|-------------|
| H1 | Body inside the room polygon | FR-38 |
| H2 | No body overlaps another body or a fixed obstacle | FR-38, FR-17 |
| H3 | Door swing zone free of bodies | FR-39 |
| H4 | No body taller than the sill inside the 500 mm zone in front of a window | FR-39 |
| H5 | Every use zone inside the room and free of non-companion bodies | FR-30 |
| H6 | Circulation: from every door, a walkway of the minimum width reaches the access zone of every item | FR-40 |
| H7 | Total price within budget | FR-33 |
| H8 | Delivery: items that ship assembled pass through the door | FR-32 |
| C1 | Completeness: every required slot is filled (reported separately; an empty room is valid but not complete) | FR-05, FR-06 |

**H6 exactly.** Rasterise bodies and walls on a 50 mm grid (a cell is blocked if it touches any body). A cell is *passable* if the W x W square centred on it contains no blocked cell, computed with a summed-area table in one pass. Door cells seed a 4-connected flood fill; a virtual strip outside each door lets the walker stand in the opening. An item is accessible if some passable, reached cell's square touches its access zone. The algorithm is integer-only, so Go and TypeScript return identical results, and it costs well under a millisecond for a 6 x 5 m room, which fits the 100 ms live-feedback budget (NFR-09) with room to spare.

**Conformance fixtures.** `spec/fixtures/validator/*.json`: room, nodes, expected violations. Both implementations must pass all of them in CI. FR-07's "20 overlapping and 20 valid placements" becomes the first 40 fixtures.

---

## 9. Solver (D2, D4, D5, D6, D8, D11)

### 9.1 Pipeline

| Stage | What happens | Output |
|-------|--------------|--------|
| S0 Room analysis | Free wall segments between openings, corners, features (window centres, wall midpoints, door sight axis), floor area | Snap sites |
| S1 Program | Slots from `programs.yaml` plus the brief; optional LLM edit in the same vocabulary | Slots with utilities |
| S2 Candidates | One shortlist call; per slot, cluster footprints into at most 5 envelopes; record members, minimum price, best unary score | Envelopes |
| S3 Structure search | Niched beam search over (slot, envelope or skip, attachment, snap), then LNS improvement | Valid structures |
| S4 Assignment | Exact multiple-choice knapsack per structure, with coherence | Products |
| S5 Polish | Re-derive poses with real dimensions; coordinate descent on the few continuous parameters; full validation | Valid designs |
| S6 Selection | Quality plus structural diversity; label each proposal by its advantage | K proposals |
| S7 Explanation | Facts from snaps, measurements and what-if probes | Facts |

### 9.2 Structure search (S3)

- **Order.** Groups by priority, anchor before dependents; among the remaining slots the most constrained first (fewest feasible candidates).
- **Candidates.** For a wall-attached slot: every free wall segment x envelope x snap (flush to each end, centred on the segment, centred on a feature, adjacent to each placed neighbour) plus a 100 mm lattice as fallback. For dependents: the attachments allowed in `groups.yaml`. Each candidate is checked against H1-H5 immediately.
- **Budget bound.** `price so far (minimum of each chosen envelope) + sum of minimum prices of the remaining required slots <= budget`, otherwise prune. The bound is admissible, so no affordable design is cut.
- **Optional slots** branch on "skip", losing their utility. This is how the item count adapts to the room (D6).
- **Niching.** The beam (width about 64) keeps at most a few states per *structural signature* (which wall each anchor is on). Without it the beam collapses to one layout family and diversity has to be faked later.
- **Leaves.** Full validation including H6. A leaf that fails only because of an optional item is repaired by dropping the lowest-utility optional item.
- **LNS.** For the best leaves: remove one group or two items, re-insert them with an exhaustive candidate scan, keep if better. Repeats until the node budget is used. This recovers what beam pruning lost.

**Size of the search.** About 200-500 feasible candidates per anchor slot, 6-12 slots, beam 64: a few hundred thousand candidate evaluations, each a handful of rectangle tests. In Go that is tens of milliseconds, against budgets of 2 s (NFR-02) and 10 s (NFR-08). The spare time goes to LNS and to running several strategies in parallel goroutines with a deterministic merge.

### 9.3 Why envelopes are sound (D4)

Every product in an envelope is no larger than the envelope in each dimension. With relational poses, shrinking an item moves it and its dependents *towards its anchor*, so each new body lies inside the union of the old bodies. Rules H1-H5 therefore stay satisfied and free space only grows. This is the design intent, not an assumption: S5 re-validates every design with real dimensions, and a failure falls back to the next structure.

### 9.4 Assignment (S4)

For each structure: choose one product per filled slot, from products that fit the slot's envelope and are not much smaller than it, maximising `sum of unary + lambda * coherence` subject to total price <= budget.

- Without coherence this is a multiple-choice knapsack, solved **exactly** by dynamic programming over the budget in 1 000 KZT steps (prices rounded up, so the budget is never exceeded). About 10 slots x 60 products x 5 000 budget steps: a few million operations.
- Coherence depends on the set, so run block-coordinate ascent: solve the DP, add each product's coherence to the current set to its unary score, solve again; 2-4 rounds, restarted from the top few anchor products.
- By-product: the DP table holds the best set for *every* budget up to B. The "saver" proposal and the message "for 80 000 KZT more you get ..." cost nothing extra.

### 9.5 Objective

Soft terms, each normalised to [0, 1], weighted per room purpose, reported in four families (FR-43):

| Family | Terms |
|--------|-------|
| Function | soft relations inside target ranges (viewing and conversation distance, desk daylight, symmetry of nightstands); utility of included optional slots |
| Comfort and space | clearances beyond the minimum; directness of door-to-anchor paths (free from the H6 grid); largest free rectangle |
| Design | number of snapped and mutually aligned edges; no dead slivers of 5-40 cm; anchor width in proportion to its wall; visual balance of mass; first view from the door; TV not facing the window |
| Style and value | taste match, set coherence, budget use |

Plus a **stability** term during re-solves: unlocked items prefer to stay where they are.

**Weights** start from the literature and hand tuning on a few reference rooms. The research-grade upgrade is to *fit* them: collect pairwise preferences (expert or study participants: "A or B?"), or use professionally designed rooms from 3D-FRONT against perturbed copies, and fit a Bradley-Terry or logistic model on term differences. The weights stay interpretable, the learning is CPU-only, and "the weights are arbitrary" stops being a valid objection at the defence.

### 9.6 Selection and naming (S6, D8)

Strategies are weight presets plus program variants: `balanced`, `open` (optional utilities down, openness up), `functional` (optional utilities up), `saver` (budget capped at about 75 %). All leaves go into one pool. Pick the best overall, then greedily add the design that maximises `quality + mu * minimum structural distance` to those already chosen, where distance counts a different anchor wall, different attachment references and different product families. FR-42's "more than 30 cm for a large item" is enforced as a final check. Each proposal gets a label from the feature in which it most exceeds the first one: free floor share, storage volume, seat count or price.

### 9.7 When no complete design exists

No silent timeout. The engine returns the best incomplete designs and a diagnosis built from necessary conditions it can state as facts: "the longest free wall segment is 1.4 m and the narrowest wardrobe is 1.5 m", "the cheapest bed plus wardrobe is 147 000 KZT; the budget leaves 90 000 KZT".

### 9.8 Alternatives considered for the solver core

| Option | Verdict |
|--------|---------|
| CP-SAT or integer programming on a grid (as in Co-Layout [R4]) | Strong on exact budgets and proofs, weak on connectivity, non-linear design terms and L-shapes, and it needs a native solver inside the Go service. **Use offline as an oracle** on small instances to measure the optimality gap of our search. |
| Simulated annealing over coordinates | Superseded by D2; kept as a benchmark baseline. |
| Differentiable optimisation from a VLM initialisation (LayoutVLM [R2]) | Needs an online VLM and gives no validity guarantee. Not adopted. |
| Fixed room templates or pattern library | Coverage is brittle: every new room shape needs a new template. Groups plus snaps compose instead of enumerate. |
| Trained scene generator (ATISS, DiffuScene) | No data matching this catalogue, no validity, GPU training. Out of scope. |

---

## 10. Explanations (D9)

1. **Facts.** Typed records with measured values: why the item is where it is (its snap), which relations hold (with distances), clearances, why this product (top terms, share of budget), what was dropped and why.
2. **What-if probes.** After the design is fixed, for each node try the next larger envelope and the best alternative wall, and record the first rule that breaks or the score that is lost: "a 180 cm bed would leave 48 cm beside the wardrobe; the minimum is 60 cm". Bounded cost: nodes x a few probes.
3. **Rendering.** Templates per fact kind in English and Russian (Kazakh later). Works with no LLM.
4. **Optional rephrasing.** The LLM receives the facts as JSON and returns one to three sentences. The output is rejected and replaced by the template if it contains a number that is not in the facts.

---

## 11. Interaction model

The API is stateless: the client sends the Design Graph with each operation and gets a new graph plus a diff.

| Operation | Behaviour | Requirement |
|-----------|-----------|-------------|
| Lock pose or product | Node becomes fixed in later solves | FR-44 |
| Alternatives (similar, cheaper, smaller) | Each candidate is tried in place by re-deriving poses and validating; returned with `fits_in_place` or `needs_rearrange` and the price difference | FR-36 |
| Swap, remove, add | Local re-solve of the affected subtree, stability term on | FR-03 |
| Re-arrange | Full solve with locks kept | FR-44 |
| Change budget or style | Assignment only (S4) when the structure still fits; otherwise re-solve | FR-24, FR-23 |
| Drag in 3D | Client-side validation with the TS kernel; relation re-inferred on drop | FR-07, NFR-09 |

**Endpoints.** `POST /api/design/proposals`, `/api/design/refine`, `/api/design/alternatives`, `/api/design/validate`, `/api/design/brief/parse` (the only one that needs the LLM). The prototype's `/api/recommendations` and `/api/layout` become thin adapters or are removed.

---

## 12. Where the LLM and VLM are used (D10)

| Use | When | Guard | Without it |
|-----|------|-------|-----------|
| Catalogue enrichment | Offline, per family, cached | Schema-validated output, confidence, review flag, spot checks | Keyword rules only |
| Brief parsing (FR-26) | Online, before design | Output is a patch to the `Brief` schema; user confirms | Form only |
| Program edits ("reading corner, no TV") | Online, before design | Only the KB vocabulary of roles and relations is accepted | Form toggles |
| Extra structure proposals | Experiment | Same IR, same validator, same score as search results; kept only if it wins | Search only |
| Critic or re-ranker | Experiment | Ranks already valid proposals; cannot change them | Score only |
| Rephrasing explanations | Online, after results | Number check against facts | Templates |

One `LLMPort` interface with timeout, cache and a provider switch. Because every proposal source emits the same Design Graph, "does the LLM add anything over search" is a clean ablation, not an argument.

---

## 13. Mapping to services and repository

| Part | Place | Notes |
|------|-------|-------|
| Geometry kernel, validator, KB loader, program, solver, assignment, explain | `core/internal/designer/...` (Go), also built as a CLI | The layout module of the architecture document, widened to the whole engine. Pure library with ports: `Catalogue`, `Taste`, `LLM`. |
| HTTP adapter, projects, persistence | `core/` (Go) | `projects.design` as `jsonb`; `designs` table for versions and alternatives; `feedback_events` |
| Enrichment, embeddings, shortlist | `pipeline/` and ML service (Python) | New table `item_enrichment`; `categories.against_wall` is replaced by type placement profiles |
| Live validation, graph rendering, proposal cards | `frontend/` (TypeScript) | Port of the kernel; runs the shared fixtures |
| Contract | `spec/` | JSON Schema for `Room`, `Brief`, `DesignGraph`, `Violation`, request and response; validator fixtures; KB schemas |

**Why Go for the engine.** The search is custom and CPU-bound; it wants parallel strategies, sub-second re-solves, and one binary. It matches ADR-1 and the layout module's owner. The one thing given up is an embedded CP-SAT, which section 9.8 moves to an offline role. Until the Go API and PostgreSQL exist, the engine runs behind a file-based catalogue adapter.

**Latency budget for one design request:** shortlist call about 300 ms, search 100-800 ms, assignment about 20 ms, polish and validation about 50 ms, explanation about 5 ms. Around 1-1.5 s in total, inside NFR-02 and far inside NFR-08. LLM text arrives afterwards and never blocks.

---

## 14. Evaluation design

**Research question for the thesis.** Does joint, envelope-based selection and placement raise the share of *complete valid* designs under tight room and budget constraints, compared with the sequential recommend-then-place pipeline?

| Element | Plan |
|---------|------|
| Benchmark | 30 rooms from `evaluation-plan.md` plus a stress set: small rooms, L-shapes, two doors, low budgets. Generated by a seeded script, committed as JSON. |
| Baselines | B1 cheapest by category; B2 random valid placement; G0 sequential pipeline (select, then place); SA over coordinates; optional LLM-direct coordinates; CP-SAT oracle on small instances |
| Ablations | no envelopes (fixed bundle), no snaps (lattice only), no niching, no LNS, no coherence, no optional slots |
| Metrics | validator pass rate (must be 100 % by construction), completeness, budget compliance, relation satisfaction, guideline score, structural diversity of the K proposals, p50 and p95 time, optimality gap versus the oracle |
| Key figure | completeness against room tightness and budget tightness, ours versus G0 |
| Human studies | blind pairwise preference ours versus G0 and B2; style coherence rating (FR-34); the planned usability study |

---

## 15. Changes this implies in existing documents

- `requirements.md` FR-40 demands walkways in every layout, while `evaluation-plan.md` accepts 95 %. With the validator gate the consistent statement is: 100 % of returned layouts pass, and completeness is reported separately.
- `architecture.md` UC-04 then UC-06 (recommend, then arrange) becomes one use case, "propose designs"; ADR-5 (boxes only) needs L-shaped footprints.
- `database-schema.md`: instance ids and attachments in placements, `item_enrichment`, type placement profiles instead of `categories.against_wall`.
- FR-22 lists kitchen-dining; the catalogue has no dining or kitchen furniture yet, so that purpose is data-gated.

---

## 16. Risks

| Risk | Mitigation |
|------|-----------|
| Layouts are valid but look mechanical | Snaps and alignment terms; fitted weights (9.5); reference rooms reviewed by a designer |
| L-shape and type extraction errors | Bounding box fallback; `needs_review` flag; type-level sanity ranges |
| Style model is weak on Russian names or on store photos | Choose the encoder on a small labelled set before building on it; attribute bank is model-agnostic |
| KB grows into a second programming language | Fixed, small set of attachment and relation kinds; schema validation; anything new needs a code change on purpose |
| Go engine and TS validator drift | Shared fixtures in CI (D3) |
| Scope | Stages S0-S6 for three room purposes first; textile and decor layers, free rotation, learned weights, LLM experiments only after the benchmark runs |

---

## 17. Implementation plan as agent work packages

Each package has one owner agent, a fixed contract, disjoint files and tests as the acceptance gate. WP0 is written first and by hand, because it is the contract everything else compiles against.

| WP | Content | Depends on | Acceptance |
|----|---------|-----------|------------|
| WP0 | `spec/` JSON Schemas, fixture format, Go module skeleton with package interfaces and ports | - | Schemas validate the examples in this document |
| WP1 | Geometry kernel and validator in Go (H1-H6, C1), 60+ fixtures | WP0 | All fixtures pass; property tests for symmetry and monotonicity |
| WP2 | Catalogue enrichment in Python: type, sanity, shape, family, placement profile; report | WP0 | Coverage and sample-audit report on the mebel.kz file |
| WP3 | Knowledge base YAML for bedroom, living room, office; loader; program synthesis | WP0 | Schema-valid; golden programs for 9 room and brief cases |
| WP4 | Envelopes, baseline shortlist adapter, assignment DP with coherence | WP0 | Budget never exceeded on 1 000 random cases; DP equals brute force on small cases |
| WP5 | Solver: room analysis, snap generators, niched beam, LNS, polish | WP1, WP3, WP4 | 100 % validator pass; deterministic output; p95 under 2 s on the benchmark |
| WP6 | Selection, facts, what-if probes, EN and RU templates | WP5 | 3 distinct proposals where the pool allows; every fact traceable to a measurement |
| WP7 | HTTP adapter and refine operations | WP5, WP6 | Contract tests against `spec/` |
| WP8 | TS kernel port, fixtures in Vitest, proposal cards in the UI | WP1, WP7 | Same fixtures pass; live validation under 100 ms |
| WP9 | Benchmark generator, baselines G0, B2, SA, evaluation script | WP5 | Reproducible CSV and the key figure |

WP1-WP4 run in parallel; WP5 follows; WP6-WP9 run in parallel.

**Before starting:** local `main` is 8 commits behind `origin/main` and has uncommitted changes; the real catalogue file `pipeline/data/mebel_kz.json` exists only on `origin/main`. The work should start from an updated branch.

---

## References

- [R1] Merrell et al., Interactive furniture layout using interior design guidelines, ACM TOG 2011; Yu et al., Make it home, ACM TOG 2011 (see `literature-review.md` [1], [2]).
- [R2] Sun et al., LayoutVLM: Differentiable optimization of 3D layout via vision-language models, CVPR 2025. https://openaccess.thecvf.com/content/CVPR2025/html/Sun_LayoutVLM_Differentiable_Optimization_of_3D_Layout_via_Vision-Language_Models_CVPR_2025_paper.html
- [R3] Littlefair, Dutt, Mitra, FlairGPT: Repurposing LLMs for interior designs, Computer Graphics Forum 2025. https://doi.org/10.1111/cgf.70036
- [R4] Co-Layout: LLM-driven co-optimization for interior layout, 2025 (preprint). https://arxiv.org/abs/2511.12474
- [R5] Raistrick et al., Infinigen Indoors: Photorealistic indoor scenes using procedural generation, CVPR 2024. https://openaccess.thecvf.com/content/CVPR2024/html/Raistrick_Infinigen_Indoors_Photorealistic_Indoor_Scenes_using_Procedural_Generation_CVPR_2024_paper.html
- [R6] Tam et al., SceneEval: Evaluating semantic coherence in text-conditioned 3D indoor scene synthesis, WACV 2026. https://arxiv.org/abs/2503.14756
- [R7] Aggregating LLM-based weak verifiers for spatial layout generation, 2026 (preprint; only the abstract and search excerpts were read). https://arxiv.org/abs/2606.05268
- [R8] SigLIP 2: Multilingual vision-language encoders, 2025 (preprint). https://arxiv.org/abs/2502.14786
- [R9] jina-clip-v2: Multilingual multimodal embeddings for text and images, 2024 (preprint). https://arxiv.org/abs/2412.08802
- Yang et al., Holodeck, CVPR 2024 (see `literature-review.md` [16]).

Preprints are listed for engineering context; the thesis literature review keeps its open-access, peer-reviewed rule.
