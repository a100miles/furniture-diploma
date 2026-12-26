**My recommendation is deterministic beam search over furniture groups, backed by strict geometric validation.** It addresses Arca’s biggest weakness: selection and placement currently run separately, so an affordable set may still be impossible to arrange.

In [layout.py](../../../backend/app/layout.py), placements are irreversible, walkway clearance is soft, and relations use the first matching anchor. [geometry.py](../../../backend/app/geometry.py) checks bounds, overlaps and door zones, but does not implement FR-39 window clearance or FR-40 connected walkways.

**Foundation shared by all three solutions**

- Extend geometry first: polygon containment, fixed obstacles, door swing, and the 50 cm window zone for items taller than the sill. Keep AABB and cardinal rotations initially. Add OBB collision checks using the separating axis theorem when free rotation becomes necessary.
- Use a conservative 5 cm occupancy grid. Expand furniture and room boundaries by 30 cm, rasterise conservatively, and check connectivity from every door to every item’s accessible front zone. Prevent diagonal corner shortcuts. Handle door thresholds explicitly.
- Add furniture instance IDs, locked poses, front-clearance metadata and explicit relation edges. Two nightstands must be separate instances.
- Return only validated layouts. Report incomplete results separately; a timeout does not prove infeasibility. Three alternatives are possible only when the constraints permit them.
- Use measured rule contributions for the 0-100 score and explanations. Hard violations must reject a layout, regardless of its score.

**1. Beam search over functional groups**

**Idea:** Keep several promising partial designs instead of committing to one placement. Search furniture choices and positions together, allowing a smaller sofa to unlock a better complete room.

**Architecture:** Replace the greedy loop in `layout.py`, then port it into the Go layout module. Have `recommender.py` supply a shortlist containing high-ranking, cheaper and smaller products, rather than only the best three by score.

Create configurable groups: bed with nightstands, sofa with coffee table and TV, desk with chair. Enumerate group orientations, wall positions and relative offsets; validate actual member footprints. Start with beam width 24 and retain different anchor-wall choices. Track cost, required categories, satisfied relations and remaining space. Insert locked objects before searching.

Select three results pairwise exceeding FR-42’s 30 cm displacement threshold for a large item; prefer different anchor walls over small shifts.

**Improvement:** Reconsiders early choices, preserves functional relationships and connects purchasing decisions to physical fit.

**Cost and risk:** Approximately 2-3 engineer-weeks, CPU only. Candidate pruning can miss valid designs; group templates require tuning.

**Evaluation:** Compare widths 8/24/48 and grouped versus individual placement using the shared benchmark below.

**First week:** Days 1-2 implement validation; day 3 define three groups; days 4-5 implement a living-room beam and compare it with greedy placement.

**2. Multiple-start simulated annealing**

**Idea:** Start from several valid layouts and improve whole arrangements through local changes. Accept occasional worse soft scores to escape local optima while rejecting hard-invalid states.

**Architecture:** Add an optimisation stage beside `layout.py`. Moves include translation, rotation, group relocation, swapping positions and substituting an unlocked product. Recompute affected relation scores and validate changed geometry and connectivity. Preserve the best complete valid layouts throughout the run.

Use seeded random generators for reproducible experiments and an archive that filters similar layouts. Group moves matter because feasible single-item moves can become trapped in crowded rooms.

This adapts established ideas: [Merrell uses hardware-accelerated MCMC](https://graphics.stanford.edu/projects/furniture/), while [Make it Home uses simulated annealing with Metropolis-Hastings search](https://www.saikit.org/static/projects/furniture/). Their results do not establish Arca’s CPU latency.

**Improvement:** Can improve earlier placements and explore arrangements outside fixed templates.

**Cost and risk:** Approximately 2-4 engineer-weeks, no GPU. Results vary by seed; narrow feasible regions can prevent useful movement. Deterministic validation still enforces ADR-3.

**Evaluation:** Run at least 20 seeds per room; report success variability and score improvement against time.

**First week:** Implement translations, rotations and group moves, maintain a valid-result archive, and benchmark at 250/500/1000 ms search budgets.

**3. CP-SAT for joint product selection and placement**

**Idea:** Express purchasing and placement as one constrained optimisation problem. Require essential furniture and budget compliance, then optimise preferences and relationships.

**Architecture:** Prototype a separate solver implementation using OR-Tools. Use integer millimetres, product-selection booleans, four facing directions, optional rectangle intervals, bounds and `add_no_overlap_2d`. OR-Tools provides [rectangle-packing examples with selection and rotation](https://github.com/google/or-tools/blob/stable/examples/notebook/examples/knapsack_2d_sat.ipynb).

Enforce category quantities, total price and locked poses. Model simple relations through coordinate inequalities. Reserve conservative circulation corridors, then apply the shared grid validator; rectangle non-overlap alone cannot establish accessibility. Reject failed candidates and retry within the remaining deadline.

Current repository documentation includes [Go solver examples](https://github.com/google/or-tools/blob/stable/ortools/sat/docs/solver.md); test native build and packaging before choosing integration. Accept `FEASIBLE` or `OPTIMAL`; `UNKNOWN` means no usable conclusion.

**Improvement:** Handles competing furniture choices and exact budget constraints systematically.

**Cost and risk:** Approximately 3-5 engineer-weeks. Connectivity, nonlinear preferences and native dependencies add complexity. I favour CP-SAT over a big-M MILP formulation for this discrete prototype, subject to benchmarking.

**Evaluation:** Compare completeness and latency against beam search; separately measure losses caused by reserved corridors.

**First week:** Build a six-item rectangular-room model, add budget and locks, then test ten crowded rooms under a time limit.

**Evaluation and whole-home extension**

Use all 30 rooms, plus 15-20-item stress cases and impossible locked configurations. Measure 100% output validity, complete-set success, ≥90% relations, three distinct alternatives, unchanged locks and p95 latency under two seconds. Reserve time for final validation; benchmark on the reference laptop. Also check budget compliance, nDCG@10 and user-rated style consistency ≥3.5/5. Door-fit filtering is a screening rule, not proof of delivery through apartment turns.

Whole-home planning should remain an extension: generate room portfolios, then choose one per room under a shared budget and style objective. Validate connected doorway routes across rooms.

**#1 pick:** Beam search. It offers the best balance of controllable runtime, understandable behaviour and implementation effort.

**Do not:** Treat collisions or walkway failures as penalties that a high aesthetic score can outweigh.