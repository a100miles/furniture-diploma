**Recommendation: build one scene-graph interface with two proposal engines: an optional LLM and a CPU-only model learned from example rooms.** Both must select real catalogue products and use the same deterministic placement solver.

The current code confirms three gaps: selection does not consider whether the complete set can be arranged; walkway clearance is only a soft penalty; and geometry validation has no window or connected-path checks. `guess_styles` also supplies unvalidated style labels.

**Shared foundation for both solutions**

- Represent furniture as instances, separate from product IDs: two bedside tables may use the same product. Graph nodes specify category, quantity, required/optional status and candidate products. Edges specify `beside`, `faces`, `near`, `aligned` or `against_wall`.
- Connect `recommender.py` and `layout.py` through bounded search: try alternative products and arrangements together. If a sofa prevents a complete layout, try a smaller sofa before removing optional furniture. Required items and locked positions remain fixed.
- Extend `geometry.py` with window-height rules and conservative occupancy-grid connectivity. Check 60 cm paths using obstacle inflation by 30 cm, including boundaries and grid discretisation margins.
- Keep a feasible incumbent during search. Return only independently validated layouts. Report missing required items and search timeout honestly; timeout does not prove impossibility.

**Solution 1: LLM as a room-program and relation compiler**

The LLM translates requests such as “a reading corner and a desk, no TV, under 600,000 KZT” into furniture roles and spatial relations. Catalogue retrieval and the solver turn those roles into a purchasable, valid room.

- **Architecture:** add proposed `scene_program.py` and `llm_proposer.py` modules in the Python ML service. Input includes room measurements, openings, locked items, confirmed preferences and allowed categories. Output contains three graph proposals, without coordinates, invented prices or product dimensions.
- **Prompt:** “Return JSON only. Propose three distinct functional arrangements. Use allowed categories and relations. Mark optional objects. Preserve locked objects. Never change measurements or invent catalogue facts.” Include two curated request-to-graph examples, borrowing the example-driven prompting idea from [LayoutGPT](https://research.google/pubs/layoutgpt-compositional-visual-planning-and-generation-with-large-language-models/).
- Validate output with Pydantic: reject unknown fields, unsupported relations, duplicate instance IDs and missing relation endpoints. Show parsed preferences for confirmation, as FR-26 requires. The core API then retrieves candidates and runs placement.
- Replace single-path greedy placement with bounded beam search over anchor walls, relation-based candidate positions and product alternatives. Start with beam width 8 and measure it. [Holodeck](https://openaccess.thecvf.com/content/CVPR2024/papers/Yang_Holodeck_Language_Guided_Generation_of_3D_Embodied_AI_Environments_CVPR_2024_paper.pdf) supports this separation, but its reported 30-second search is not evidence for Arca’s two-second target.
- **Improvement:** understands activities, exclusions and unusual combinations beyond the current fixed room-category lists. Alternative graphs can change functional organisation, rather than merely shifting furniture.
- **Cost and risks:** no local GPU or training. Allow one hosted text-model call per changed brief, cache validated graphs, cap tokens and impose a monthly spending ceiling. Risks include contradictory relations, weak Kazakh parsing and latency.
- **Degradation:** use authored room graphs and structured forms when the LLM fails. Keep the LLM outside the layout timing path; report language-processing latency separately.
- **Evaluation:** use the shared benchmark below, plus Russian/Kazakh parsing accuracy, invalid-graph rate, instruction satisfaction, cost per accepted design and API-outage tests.
- **First week:** days 1-2 define the graph and 30 multilingual examples; days 3-4 implement validation and authored fallback graphs; day 5 compare graph-guided candidate generation with the current greedy method.

**Solution 2: learn reusable room patterns, serve them on CPU**

Extract furniture co-occurrence, relative placement and size distributions from 3D-FRONT, then retrieve patterns suited to the user’s room. Instantiate those patterns with Kazakhstan catalogue products and repair geometry through the solver.

- **Architecture:** an offline Python extractor produces compact graph templates and statistics. Store category counts, anchor-relative offsets, wall distances, orientation frequencies and observed size ranges. Normalise distances by room or anchor dimensions.
- Retrieve perhaps ten examples by room purpose, aspect ratio, area and required categories. Sample several graphs, then use beam search to choose products under budget, considering visual style, pairwise compatibility, size and layout feasibility.
- Use cached CLIP image embeddings for catalogue style signals; keep uncertain tags explicit rather than silently treating every unclassified item as modern. Cross-category embedding similarity needs human validation before calling it compatibility.
- **Improvement:** replaces fixed category lists and hand-tuned distances with observed alternatives. It can propose different furniture sets, while respecting actual catalogue dimensions.
- **Cost and risks:** no neural layout training and no runtime LLM bill. Initial work is data access, category mapping and coordinate cleanup. Dataset bias and poor category coverage remain risks; retain authored graphs for unsupported rooms.
- [ATISS](https://github.com/nv-tlabs/ATISS) and [DiffuScene](https://github.com/tangjiapeng/DiffuScene) provide pretrained models, but integrating their datasets, preprocessing and generated objects with real products is substantial work. Use them as optional offline experimental baselines, not production dependencies.
- **Evaluation:** use the shared benchmark, plus held-out apartments, retrieval coverage and an ablation comparing authored graphs against learned patterns.
- **First week:** days 1-2 confirm dataset access and inspect 30 scenes; days 3-4 extract and visualise relations; day 5 retrieve patterns for ten rooms and substitute real products.

**Shared acceptance test**

Compare current greedy placement, authored graphs, LLM graphs and learned graphs using identical catalogue snapshots and solver budgets. Require 100% geometric validity, at least 90% relation satisfaction, unchanged locks, budget compliance and three alternatives meeting FR-42’s displacement threshold. Measure complete-set success separately so empty or partial layouts cannot inflate validity. Test nDCG@10, style ratings of at least 3.5/5, and p95 layout latency below two seconds for 5-20 items.

Generate scores and explanations from measured solver terms, never LLM judgment. Door-fit checks must state their simplified dimensional assumptions.

Whole-home planning should remain a later extension: allocate room roles and a shared budget, then solve rooms separately.

**My #1 pick is Solution 2**, with Solution 1 added as optional language input. It improves actual furnishing decisions without an API or GPU dependency.

**Do not train an end-to-end diffusion room designer for this diploma.**