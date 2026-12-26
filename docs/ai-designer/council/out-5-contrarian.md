**What would beat the current plan: jointly choose furniture and arrange it using a small library of room patterns, then return three validated alternatives.** My judgement is that this offers the strongest diploma result per hour: real local products, visible design choices, measurable improvements, and reliable interaction.

The current plan has four weaknesses:

- `recommender.py` checks individual fit, then selects a budget bundle before testing collective fit. Better image ranking will not fix an unplaceable set.
- `geometry.py` checks bounds, overlap and door rectangles, but not windows or walkway connectivity. A deterministic algorithm guarantees only the constraints actually implemented.
- The brief asks for layout generation below 2 seconds; NFR-08 permits 10 seconds. The evaluation plan also permits 5% clearance violations, while FR-40 requires clear paths throughout. Resolve these differences before experiments.
- Whole-apartment planning is explicitly outside the proposal’s scope. Adding it now creates a second project.

**1. Room-archetype library with joint selection and placement**

Represent good room designs as adjustable patterns: a bed with storage and bedside tables, or a sofa facing a TV with an optional reading corner. Fill these patterns with real products while searching over both furniture choices and positions.

- **Architecture:** Add JSON patterns containing roles, required categories, relative positions, clearances and optional items. Extend `recommender.py` to retain five candidates per role, including cheaper and smaller choices. In `layout.py`, use beam search, initially width 20, over product assignments, anchor walls and group placements. Apply cheap geometric pruning during search and full validation before returning results. Locked items become fixed anchors.
- **Improvement:** The system can replace an oversized sofa with a smaller one instead of recommending it and later reporting failure. Functional relationships exist by construction, rather than depending entirely on placement scores.
- **Cost and risk:** Estimated 10-15 person-days for a useful prototype; no GPU or external API. Pattern coverage is the main risk. Start with bedrooms, living rooms and offices; retain the current greedy method as fallback.
- **Evaluation:** Compare complete furnishing rate, retained required items, functional relationships, blind preference and runtime against the current pipeline. Test unseen dimensions and opening positions so the benchmark does not simply reproduce the patterns.
- **First week:** Days 1-2: define six patterns across three room types. Days 3-4: implement beam search and cheaper/smaller substitutions. Day 5: benchmark failures and demonstrate three alternatives.

**2. Direct LLM proposals with bounded validator repair**

Test the radical shortcut: give an existing external instruction LLM the room and a shortlist of products, and request complete furniture selections and coordinates. Return precise validation errors for one repair attempt, then fall back to deterministic generation.

- **Architecture:** A Python proposal adapter receives dimensions, openings, budget, fixed placements and catalogue IDs. Prompt: “Use only supplied IDs. Preserve locked placements. Return JSON containing selections, coordinates, rotations and intended relationships.” Validate schema, prices and geometry locally. Repair feedback names the offending objects and measured violation.
- **Improvement:** This could handle unusual requests and combinations without authoring many rules. It is also a cheap experiment that could disprove the need for a complex proposal layer.
- **Cost and risk:** Estimated 3-5 person-days for the experiment, plus metered API use; no local GPU. Latency, numeric mistakes and repair instability make it unsuitable as the only production path. Holodeck’s experiments favoured relational constraints over direct LLM coordinates, so direct placement must earn its place through measurement. [Holodeck paper](https://openaccess.thecvf.com/content/CVPR2024/papers/Yang_Holodeck_Language_Guided_Generation_of_3D_Embodied_AI_Environments_CVPR_2024_paper.pdf)
- **Evaluation:** Measure first-attempt validity, validity after repair, complete furnishing rate, human preference, total latency and cost. Count fallbacks separately. Repeat requests to expose instability; do not report only successful examples.
- **First week:** Day 1: schema and shortlist. Days 2-3: proposal and error feedback. Days 4-5: run all 30 rooms and decide whether the measured benefit justifies keeping it.

**3. Generate many candidates, then rank; optionally add a visual critic**

Keep the existing placement machinery but generate several genuinely different complete designs. Rank valid designs first with explicit features, then experimentally add a vision-language critic.

- **Architecture:** In `layout.py`, vary anchor walls, placement order, product bundles and seeded tie-breaking. Start with 12 candidates under a time limit. Reject invalid results, then select three using quality and diversity. In `Scene.tsx`, produce labelled top-down views; give an optional external critic these views plus product-photo contact sheets and requested preferences.
- **Improvement:** Multiple attempts reduce dependence on one irreversible greedy choice. Different bundles also explore budget and style tradeoffs.
- **Cost and risk:** Estimated 5-8 person-days without the critic; another 3-5 for the experiment. Generation can multiply runtime. A top-down image of coloured boxes provides little evidence of furniture style, so photos matter; the critic never certifies geometry.
- **Evaluation:** Compare one versus 4 versus 12 candidates, then deterministic ranking versus critic ranking. Use blind human preference and layout diversity, alongside validity and runtime. Prevent the critic from becoming its own evaluator.
- **First week:** Days 1-2: seeded variation. Days 3-4: deduplication, diversity selection and ranking. Day 5: preference comparison before adding any critic.

Across all options, first build the missing window and conservative 60 cm path checks. Report **validity and completion separately**: returning nothing is not successful furnishing, and a search timeout does not prove infeasibility. Evaluate nDCG against both cheapest-first and the current scorer, using independent labels rather than `guess_styles`.

For commission impact, demonstrate: three alternatives, lock the sofa, lower the budget, regenerate, and explain the measured changes. Improve category-shaped parametric furniture and show product photos alongside it.

I would defer backend migration and extra infrastructure until quality is measured, proposing explicit revisions where existing requirements mandate them. Benchmark exact vector search before HNSW; pgvector supports exact search by default. [Documentation](https://github.com/pgvector/pgvector#Indexing)

**My #1 pick is option 1**, with option 3 added only after the joint search works. It directly addresses the current pipeline’s biggest weakness and supports a clear experimental contribution.

**Do not train a scene-generation model for this diploma.** Spend that time on valid complete rooms, catalogue quality and convincing evaluation.