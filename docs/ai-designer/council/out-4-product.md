**Arca will feel like a designer when it understands priorities, offers complete room options, and preserves decisions during refinement.** A useful interaction is: brief -> three furnished plans -> compare tradeoffs -> refine -> save.

The current pipeline selects a bundle before testing its complete arrangement. Also, [layout.py](../../../backend/app/layout.py:110) treats clearance as a soft penalty, while [geometry.py](../../../backend/app/geometry.py:54) does not validate windows or connected walkways. These gaps must be fixed before promising that a design “works.”

**1. A guided design consultation with three complete proposals**

**Idea:** Collect a short practical brief, then present three complete furniture sets with validated layouts. Give each proposal a clear purpose, such as “more storage,” “more open space,” or “lower cost,” supported by actual differences.

- **Interaction:** Ask room dimensions and openings, activities and occupants, furniture to keep, required items, budget, then style examples with “no preference.” Show an editable brief summary before generation. Ask another question only when it could change the design.
- **Architecture:** Add a `DesignBrief` and `RoomProposal` orchestration layer around `recommender.py` and `layout.py`, later owned by the Go core API. Store item quantities, relations, placements, budget, preferences and evidence. Use a bounded beam search over category candidates; test complete sets through the solver and try smaller replacements when placement fails. Keep the existing ranker interface for the planned CLIP replacement.
- **Alternatives:** Use three objective profiles and different anchor placements. Deduplicate by major-item positions and functional arrangement; a 31 cm movement alone should not count as a useful alternative. If three valid options cannot be found, explain the limit.
- **Explanations:** Derive text from computed facts: “This smaller sofa leaves an 82 cm route; it seats fewer people.” Show a 0-100 preference score with component breakdown, separately from validity. An optional LLM may phrase evidence but cannot invent it.
- **Improvement:** Users compare coherent rooms instead of category lists, and selection can recover from layout failure.
- **Cost and risk:** Medium, roughly 2-3 team weeks for a narrow version, CPU only. Search can become slow; cap candidates and benchmark completeness as well as speed.
- **Evaluation:** Three meaningfully different valid options, required-item coverage, budget compliance, style rating >= 3.5/5, and ranking against both existing baselines.
- **First week:** Days 1-2: brief and comparison prototype; days 3-4: connect complete proposals for living rooms; day 5: test with three novices.

**2. A designer that works with the user’s edits**

**Idea:** Let users keep a product, lock its position, or request a local change while Arca repairs the remaining arrangement. Preview the changes and explain their consequences before applying them.

- **Interaction:** Selecting an item exposes “keep this product,” “lock position,” “cheaper,” “smaller,” and “similar.” After a manual move, offer “rearrange around this.” Show moved objects as ghosts, the price difference, Apply and Undo.
- **Architecture:** Extend placement contracts with stable instance IDs, product retention and position locks. Instance IDs must survive save/load so two identical nightstands remain distinct. Seed `layout.py` with locked objects; use bounded local search over unlocked items, penalising displacement, rotation and product replacement. Pass retained items and remaining budget into `recommender.py`.
- **Control:** Product retention allows movement; position locking fixes coordinates and orientation. Neither is silently relaxed. If locks conflict, explain the conflict and offer explicit unlock or replacement choices.
- **Improvement:** The current greedy pass starts fresh. This approach preserves user effort and makes refinement predictable. Efficient correction and accessible explanations also follow established [human-AI interaction guidance](https://www.microsoft.com/en-us/research/articles/guidelines-for-human-ai-interaction-eighteen-best-practices-for-human-centered-ai-design/).
- **Cost and risk:** Medium, roughly two team weeks for a narrow version; no new model needed. Too many locks may prevent useful solutions.
- **Evaluation:** Exact lock preservation, valid repairs, replacement relevance, repair latency, undo correctness, and successful recovery from conflicting locks.
- **First week:** Day 1: define lock semantics; day 2: preserve instance IDs; day 3: implement seeded placement; day 4: preview and undo; day 5: test crowded rooms and impossible locks.

**3. A home design workspace with honest visualisation**

**Idea:** Extend successful room designs into a shared home brief, budget and purchase plan. Let users approve rooms independently while seeing how later decisions affect the whole home.

- **Architecture:** A future `HomeProject` contains room projects, shared preferences, retained furniture and a budget ledger. Reuse solution 1 per room; reserve budgets for unfinished rooms and spend only the uncommitted balance. Palette preferences influence ranking without requiring every room to look identical.
- **Whole-home flow:** Choose room priorities -> allocate budget -> design one room -> approve -> continue. Rebalancing previews affected rooms and requires an explicit Apply.
- **Rendering:** Extend `Scene.tsx` with dimension labels, clearance overlays and simple category shapes inside catalogue bounding boxes. Pair these with actual product photos. Label appearance as approximate; `store_catalog.py` currently guesses styles, so explanations should identify inferred attributes. Door screening from product dimensions must not become a delivery guarantee when packaging and access-route data are missing.
- **Improvement:** Separate room decisions become a coordinated purchase plan with consistent assumptions.
- **Cost and risk:** Medium-high, several additional weeks. Whole-apartment planning is explicitly outside current scope, so defer this until the room workflow passes evaluation.
- **Evaluation:** Budget totals, preservation of approved rooms, cross-room consistency ratings and user understanding of visual limitations.
- **First week:** Prototype a two-room budget ledger and navigation flow using saved room proposals; test comprehension before implementing home-wide optimisation.

**Evaluation across the proposals:** Align repository targets with the brief: 100% hard validity, >= 90% functional relations, and generation under 2 seconds for 5-20 items. Report missing items and failures separately so empty or incomplete layouts cannot inflate validity.

Use the planned 10-12 participant, counterbalanced manual-versus-assisted study with matched rooms. Add lock-and-refine and impossible-request tasks. Measure completion, time, confidence, constraint understanding and perceived control. Administer standard SUS after each condition, retaining the >= 68 target; SUS measures perceived usability, so assess designer quality separately. See [Brooke’s retrospective](https://uxpajournal.org/wp-content/uploads/sites/7/pdf/JUS_Brooke_February_2013.pdf). Report paired differences and uncertainty.

**My #1 pick is solution 1:** it directly joins furniture selection and arrangement into a useful design decision. Build solution 2 next.

**Do not build a photorealistic image generator:** catalogue-linked dimensions, useful alternatives and dependable refinement deserve the team’s limited time.