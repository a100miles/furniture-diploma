# Solver: structure search and scoring

Normative for the Go engine. Read `conventions.md` and `validator.md` first. Rationale: `../docs/ai-designer/system-design.md`, section 9.

The solver places *envelopes* (size classes), not products. Its output is a set of valid *structures*: Design Graphs whose nodes have envelope dimensions, an attachment and a derived pose. Products are assigned afterwards.

## 1. Vocabulary

- **Instance**: the k-th item of a slot (`k = 0 .. count_max - 1`). All instances of one slot use the same envelope, because they will receive the same product.
- **Decision**: one instance is either *placed* (envelope + attachment) or *skipped*. Instance `k` of a required slot may be skipped only when `k >= count_min`; every instance of an optional slot may be skipped. Once an instance of a slot is skipped, all later instances of that slot are skipped.
- **H8 and envelopes**: the delivery rule needs real product dimensions, so nodes without a product are validated with `ships_assembled` off; H8 is enforced when products are assigned.
- **Profile of a node**: the conservative merge of the placement profiles of its `types` (section 2).
- **Footprint in version 1**: always the bounding box, also for L-shaped products (`rects_mm` is ignored). This over-estimates and is therefore safe.

## 2. Conservative profile merge

For a node whose `types` has several entries (an envelope that mixes types), the profile is:

| Field | Merge |
|-------|-------|
| `wall` | the strictest: required > preferred > free |
| `back_gap_mm` | maximum |
| `zones` | per side: present if any type has it; depth = maximum; companions = intersection over the types that have the zone; `any_of` kept only when every type that has the zone uses the same key, and only if every type has the zone with a key, otherwise the zone is required (empty key) |
| `access` | sides present in every type; depth = minimum |
| `ships_assembled` | true if any type is |

With one type the merge is the identity. A product assigned later has a profile that is no stricter than the merged one.

## 3. Room analysis

- **Free segment** of a wall: a maximal interval of the wall that contains no door opening. Windows do not cut segments. Segments shorter than 300 mm are dropped.
- **Features**: for every window its wall, interval, centre and sill; for every door its wall, interval and centre.
- **Wall anchors** for an item of width `w` on wall `i`: for every free segment `[a, b]` with `b - a >= w`:

  | Anchor | `anchor_mm`, `align` | `snap` |
  |--------|----------------------|--------|
  | flush to the segment start | `a`, `start` | `corner_start` if `a = 0`, else `opening_edge` |
  | flush to the segment end | `b`, `end` | `corner_end` if `b` = wall length, else `opening_edge` |
  | centred on the segment | `(a + b) / 2`, `center` | `wall_center` if the segment is the whole wall, else `segment_center` |
  | centred on a window inside the segment, when the item fits there | window centre, `center` | `window_center` |
  | lattice: item start at `a + n * 100`, every `n >= 1` that fits | start coordinate, `start` | `lattice` |

  Anchors that give the same pose are merged, keeping the first in the order above.
- **Neighbour anchors** (generated during the search): for every already placed node attached to the same wall (`wall` or `opposite`), flush to its start edge (`align: end`) and to its end edge (`align: start`) with gap 0, `snap: beside_node`.

## 4. Candidates of a decision

For the instance of a slot, for every allowed envelope of the slot (all of them for instance 0, only the envelope of instance 0 for later instances) and every `place` option of the slot:

| Option kind | Candidates |
|-------------|------------|
| `wall` | every wall, every wall anchor and neighbour anchor; `gap_mm` = profile `back_gap_mm` |
| `beside` | every placed node with role `ref_role`, every side in `sides`, the option's `align`, `gap_mm` = the lower bound of the option's range |
| `front_of` | every placed node with role `ref_role`, `offset_mm = 0`, the option's `facing`, `gap_mm` = lower bound and upper bound of the range (two candidates when they differ) |
| `opposite` | every placed node with role `ref_role`, every wall whose inward normal opposes the reference's front, `offset_mm` in `0, +200, -200, +400, -400`, `gap_mm` = profile `back_gap_mm` |

A node whose profile says `wall: required` must end up with its back on a wall: `wall` and `opposite` candidates always qualify; a `beside` candidate qualifies only when its reference is attached to a wall and the candidate's `align` is `back`; `front_of` candidates are dropped.

A candidate is **locally valid** when the node with its derived pose passes H1-H5 against the room, the obstacles and all placed nodes, in both directions for H5 (its zones against their bodies and their zones against its body), with companions honoured. Only locally valid candidates enter the search. H6 is checked on complete structures.

## 5. Search

Input: normalized room, brief, slots, the envelopes of each slot, the knowledge base, optional fixed nodes (posed, locked; they occupy their slot instances first), a score function, options.

1. **Order of decisions.** Slots in program order, but all anchor slots first; within a slot, instances in order.
2. **Budget bound.** A state is dropped when `sum of min_price_kzt of the envelope of every placed instance + sum over unplaced required instances of the cheapest envelope of their slot > budget`. A budget of 0 or less means no limit.
3. **Beam.** Keep at most `beam` states per decision level. Take states in rank order, at most `niche_cap` per signature; if that leaves the beam short, fill it with the best of the states passed over. The **signature** of a state is the list of `(slot id, wall index)` of its placed anchor-slot instances that are attached to a wall, or `-` for skipped ones. States are ranked by the score function (higher is better), ties by the canonical encoding of the state (the list of decisions as strings, compared lexicographically).
4. **Dependents without a reference.** A place option whose reference role has no placed node yields no candidates. An instance without candidates is skipped if skipping is allowed; otherwise the state is dropped.
5. **Leaves.** Each surviving state becomes a graph; poses are re-derived with the attachment package and the full validator runs (all rules except H7 and H8, which need products). A leaf that fails is repaired by removing, one at a time, the removable node (an instance beyond `count_min`, together with the nodes that reference it) with the lowest slot utility among the nodes named in the violations, at most 3 removals; if it still fails it is discarded.
6. **Large neighbourhood search.** For each of the best `lns_top` leaves, repeat `lns_iters` times with a seeded generator: remove one group (all nodes of a random group that contains no fixed node) or two random unfixed nodes, plus everything that references a removed node; re-run steps 1-5 for the removed instances only, with the rest fixed and a beam of 8; accept the best result if it is valid and scores higher.
7. **Output.** All distinct valid structures found, best first, each with its score, signature and minimum cost. Two structures are the same when their canonical encodings are equal. The search also reports, per required slot that no structure could place, the reason: `no_envelope` (empty shortlist), `no_local_candidate` (nothing passed H1-H5 even in an empty room), `budget`, or `crowded` (placed in an empty room but in no complete structure).

**Determinism.** No wall-clock input. Same input and options give the same output, including order. All tie-breaks are canonical; maps are never iterated for output order.

**Callers.** The engine searches with at most 5 envelopes per slot and, only while no structure ends up with products, again with 15 and then 60: coarse envelopes can miss a small room that a real product fits. A structure whose attachments no longer resolve with the real product sizes is refused like one that breaks a rule.

Default options: `beam 48`, `niche_cap 6`, `lns_top 6`, `lns_iters 60`, `seed 1`.

## 6. Score

`score = sum(family weight * family value) / sum(family weight)` over the families that have at least one applicable term; family weights come from the knowledge base per purpose. A family value is the weighted mean of its applicable terms. Every term is in `[0, 1]`. `ramp(x, lo, hi)` is 0 at or below `lo`, 1 at or above `hi`, linear between (and the mirror image when `lo > hi`).

| Family | Term | Weight | Definition |
|--------|------|-------:|------------|
| function | `utility` | 3 | `sum over slots of utility * placed / count_max` divided by `sum over slots of utility` |
| function | `relations` | 2 | mean over the knowledge-base relations whose roles are both present (for every pair of nodes with those roles, take the best pair). `distance`: edge-to-edge distance of the two bounding boxes; 1 inside `[min, max]`, falling linearly to 0 at `min / 2` and at `1.5 * max`. `facing`: `ramp(cos, 0, 0.9)` of the angle between the front of the `from` node and the direction to the centre of the `to` node. `near_window`: 1 when the node's bounding box is within 1000 mm of a window strip, falling to 0 at 3000 mm; not applicable in a room without windows. `symmetry`: 1 when the `to` node has a `from` node on both sides, 0.5 with one, not applicable with none |
| comfort | `openness` | 2 | `ramp(1 - footprint area / room area, 0.45, 0.70)` |
| comfort | `walkway` | 2 | share of nodes with access zones that are accessible from every door for a walker of the preferred walkway width (ergonomics `walkway.preferred_mm`). Complete structures only; not applicable in a room without doors |
| comfort | `door_clearance` | 1 | mean over doors of `ramp(d, 600, 1200)` where `d` is the distance from the centre of the door opening to the nearest footprint |
| design | `snap` | 2 | mean over nodes attached by `wall` or `opposite`: 1 for `corner_start`, `corner_end`, `wall_center`, `window_center`, `beside_node` and for `opposite` with offset 0; 0.6 for `opening_edge`, `segment_center` and `opposite` with an offset; 0.2 for `lattice`; nodes with `manual` are not counted |
| design | `slivers` | 2 | along every wall, the gaps between consecutive wall-attached footprints and between them and the ends of their free segment; a gap in the open interval `(50, 300)` mm is a sliver; value = `1 - slivers / gaps`; not applicable with no gaps |
| design | `proportion` | 1 | mean over anchor-slot nodes attached to a wall of the value of `width / wall length`: 1 inside `[0.35, 0.75]`, falling linearly to 0 at 0.15 and at 1.0 |
| design | `prefer` | 2 | mean over nodes of the best-satisfied hint among the `prefer` hints of the place option kind they use: `wall_center` and `corner` from the snap label; `near_window` as in `relations`; `away_from_door`: `ramp(d, 1000, 2500)` of the distance from the node centre to the nearest door centre. Nodes without hints are not counted |
| design | `balance` | 1 | `1 - ramp(dist, 0, 0.35 * half diagonal of the room bounds)`, where `dist` is the distance from the centre of the room bounds to the centroid of the footprints weighted by `w * d * h` |
| style_value | `taste`, `coherence`, `budget_use` | 2, 1, 1 | supplied after product assignment: mean unary score, coherence, and `ramp(total / budget, 0.5, 0.85)`; the family is not applicable before assignment |
| wishes | `near` | 1 | mean over the nodes whose role is in `brief.near` of `1 - ramp(d, 0, 3000)`, where `d` is the distance in mm from the node centre to the wished point; not applicable without wishes. The family weight is fixed at 0.8, not taken from the knowledge base |

The score is defined on partial graphs too: terms simply see fewer nodes. The search calls it on partial states without `walkway`.

A score shown to the user is `round(100 * score)`, with the four family values as the breakdown.
