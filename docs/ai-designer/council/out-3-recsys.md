**My recommendation: start with frozen image embeddings plus constrained set selection.** Add learned compatibility only after measuring this baseline. All three options below preserve ADR-2 and ADR-3: Python proposes furniture and relations; Go verifies budget and geometry.

The current gaps are concrete: [choose_bundle()](../../../backend/app/recommender.py:133) can return an over-budget or incomplete set; [fits_room()](../../../backend/app/recommender.py:63) ignores door passage and height; [store_catalog.py](../../../backend/app/store_catalog.py:77) drops photos and materials during conversion.

1. **Zero-shot style features + budget optimisation**

   **Idea:** Encode catalogue photos once, then describe each item with style and visual-attribute scores without training a model. Select the whole furniture set jointly, so a slightly cheaper sofa can fund better matching storage.

   **Architecture:** Add an offline embedding job and `style_features` module in the Python ML service. Compare `openai/clip-vit-base-patch32` with `google/siglip-base-patch16-224` using identical catalogue photos and held-out judgments. Both support image/text matching through [Transformers](https://huggingface.co/docs/transformers/model_doc/siglip).

   Use category-specific prompts such as “a Scandinavian coffee table with light wood and simple lines.” Score style, colour and visible finish separately. Treat these as uncertain predictions, with multiple tags or “unknown”; do not force everything into `modern`. Preserve retailer facts separately from inferred appearance.

   Replace greedy bundle selection with a multiple-choice knapsack using OR-Tools CP-SAT: required category counts, integer KZT prices, excluded items and fixed selections. Retain approximately 20 candidates per category, including cheap and small options. Maximise individual utility plus agreement between style/attribute profiles. This compatibility term is a hypothesis to test, not established design knowledge.

   **Improvement:** Better style coverage than keyword guessing, complete sets under budget, and flexible spending across categories.

   **Cost and risks:** Roughly two student-weeks; CPU embedding runs happen offline. Backgrounds, upholstery variants and vague style prompts can mislead the encoder.

   **Evaluation:** Compare both encoders against the rule scorer on nDCG@10 and blind set ratings. Measure tagging coverage and precision together.

   **First week:** Days 1-2 preserve images and audit 300 products; days 3-4 cache embeddings and compare prompts; day 5 demonstrate constrained sets and impossible-budget cases.

2. **Learn a small “complete-the-look” compatibility model**

   **Idea:** Learn which furniture pairs work together using a small local judgment dataset. Condition recommendations on the user’s existing furniture, allowing a table to complement a sofa even when their photos look different.

   **Architecture:** Keep the encoder frozen. Collect approximately 600 pair judgments across sofa-table, bed-nightstand and desk-chair combinations, including difficult negatives with similar colours but conflicting designs.

   Fit regularised logistic regression on 10-20 features: style-profile agreement, colour harmony, finish agreement, category pair, dimension ratios and image similarity. A [scikit-learn pipeline](https://scikit-learn.org/stable/modules/compose.html#pipeline) keeps scaling and fitting together. Feed predicted compatibility into the set optimiser from option 1, averaging over relevant relationships rather than every possible pair.

   The [Complete the Look paper](https://openaccess.thecvf.com/content_CVPR_2019/html/Kang_Complete_the_Look_Scene-Based_Complementary_Product_Recommendation_CVPR_2019_paper.html) supports modelling contextual compatibility; this proposed small classifier is a simpler local experiment.

   **Improvement:** Directly targets set coherence and “match my existing sofa,” beyond independent item relevance.

   **Cost and risks:** Two to three additional weeks, mainly annotation; training needs no GPU. Small samples can learn annotator preferences or retailer photography.

   **Evaluation:** Hold out product families and duplicate images across splits. Compare against raw cosine similarity and option 1 using compatibility judgments, conditional nDCG@10 and blind set ratings.

   **First week:** Define the rubric Monday, label Tuesday-Thursday, train and inspect errors Friday. For cold start, ask users to choose three favourite product photos; no interaction history is required.

3. **Curated room capsules with controlled substitutions**

   **Idea:** Author a small library of coherent room recipes, then substitute real catalogue items within budget. Each recipe combines appearance, required furniture and functional relationships.

   **Architecture:** Store approximately 15 recipes across three room purposes and five styles. A recipe contains category counts, palette, reference products, allowed finishes and relations such as `nightstand beside bed`.

   Retrieve replacements using option 1’s features, then jointly select and place them. Return three validated arrangements with meaningful positional differences; alternative capsules can additionally offer different furniture choices.

   **Improvement:** Stronger initial design direction and clearer explanations than independently ranking categories.

   **Cost and risks:** One to two weeks plus designer review; negligible online ML cost. Limited recipes can produce repetitive rooms or fail when catalogue coverage is poor.

   **Evaluation:** Compare capsule sets with option 1 on coherence, user preference and catalogue coverage. Record failures instead of silently dropping required furniture.

   **First week:** Build six recipes, manually verify their catalogue candidates, connect relation metadata, and test them across the 30-room benchmark.

**Shared requirements for every option:**

- Preserve Russian/Kazakh titles. Map category, colour and material aliases to structured IDs and English prompts. Original [CLIP](https://huggingface.co/openai/clip-vit-base-patch32) and the selected [SigLIP checkpoint](https://huggingface.co/google/siglip-base-patch16-224) should not be assumed to understand Kazakh titles reliably.
- Door width alone cannot prove delivery access. Use declared bounding-box passage assumptions, doorway height and package dimensions where available; mark missing access data as unverified. W×D×H alone cannot establish passage around corridor turns.
- Accept a set only when every required item is placed and authoritative validation passes windows, door zones and 60 cm paths. A search timeout means “no solution found yet,” not proven infeasibility; [CP-SAT distinguishes these statuses](https://developers.google.com/optimization/cp/cp_solver).
- Use 50-100 held-out queries with independent 0-2 labels. Report nDCG@10 against both cheapest-first and the existing scorer, plus coherence ≥3.5/5, complete-set success, budget compliance and laptop latency. Test 100% validity separately from generation success.
- Whole-home planning is a later extension: choose among validated room bundles under one household budget, including delivery costs.

**#1 pick: option 1**, because it directly improves the existing interface, requires no training labels and creates a measurable diploma experiment.

**Do not fine-tune a large end-to-end scene model before the catalogue, feasibility checks and evaluation set work reliably.**