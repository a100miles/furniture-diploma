# Benchmark results

Rooms: 42 (30 core, 12 stress), generated from seed 20261116; budget levels 1.0, 1.25, 1.5, 2.5 times the cheapest complete set; 168 cases.

Catalogue: `mebel_kz.enriched.json`, SHA-256 `eee2ebdf2550611150dc83e301b0f46612b7ef05ff6167e7cd126eddda05cbd6`, 4084 products.

C_min, the price of the cheapest complete set of a room, was obtained by running the program and the shortlist of the room with a budget of 10^12 KZT, so that no price filter applies, and summing count_min times the cheapest shortlisted product over the required slots. Each budget is the level times C_min, rounded up to 1 000 KZT.

C_min by purpose, KZT: bedroom 177 470 - 177 470 (median 177 470); living_room 198 980 - 198 980 (median 198 980); office 152 980 - 152 980 (median 152 980).

## Tables

**Table 1. Per method**

| method | cases | complete % | valid % | mean proposals | mean points | mean items | mean utility | mean diversity |
|---|---|---|---|---|---|---|---|---|
| joint | 168 | 92.9 | 100.0 | 2.73 | 79.1 | 2.84 | 0.570 | 0.815 |
| seq_quality | 168 | 92.9 | 100.0 | 2.78 | 78.8 | 2.77 | 0.562 | 0.728 |
| seq_cheapest | 168 | 92.9 | 100.0 | 2.79 | 78.2 | 3.06 | 0.596 | 0.729 |
| greedy | 168 | 90.5 | 100.0 | 0.90 | 76.5 | 2.42 | 0.507 | - |
| no_lns | 168 | 92.9 | 100.0 | 2.73 | 78.9 | 2.79 | 0.564 | 0.816 |
| no_niche | 168 | 92.9 | 100.0 | 2.52 | 79.0 | 2.83 | 0.570 | 0.615 |
| random | 42 | 92.9 | 7.1 | 9.29 | 72.3 | 2.85 | 0.591 | - |

Means of points, items and utility are over the cases with at least one proposal (joint 156/168, seq_quality 156/168, seq_cheapest 156/168, greedy 152/168, no_lns 156/168, no_niche 156/168, random 39/42), those of the best proposal: the best complete one, else the first. Mean diversity is over the cases with at least two proposals. A case without proposals is vacuously valid. For `random` a case is the set of its 10 layouts: proposals is 10, complete means at least one layout is complete, valid means all 10 layouts pass the validator, and points, items and utility are those of the best-scoring layout, scored without the style family.

**Table 2a. Complete % by budget level (multiple of the cheapest complete set)**

| level | joint | seq_quality | seq_cheapest | greedy | no_lns | no_niche |
|---|---|---|---|---|---|---|
| 1.0 | 92.9 | 92.9 | 92.9 | 92.9 | 92.9 | 92.9 |
| 1.25 | 92.9 | 92.9 | 92.9 | 92.9 | 92.9 | 92.9 |
| 1.5 | 92.9 | 92.9 | 92.9 | 85.7 | 92.9 | 92.9 |
| 2.5 | 92.9 | 92.9 | 92.9 | 90.5 | 92.9 | 92.9 |

**Table 2b. Complete % by room group, all levels**

| group | joint | seq_quality | seq_cheapest | greedy | no_lns | no_niche |
|---|---|---|---|---|---|---|
| core | 96.7 | 96.7 | 96.7 | 94.2 | 96.7 | 96.7 |
| L-shaped | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| tiny | 66.7 | 66.7 | 66.7 | 62.5 | 66.7 | 66.7 |

**Table 2c. Complete % by room group and budget level**

| group and level | joint | seq_quality | seq_cheapest | greedy | no_lns | no_niche |
|---|---|---|---|---|---|---|
| core 1.0 | 96.7 | 96.7 | 96.7 | 96.7 | 96.7 | 96.7 |
| core 1.25 | 96.7 | 96.7 | 96.7 | 96.7 | 96.7 | 96.7 |
| core 1.5 | 96.7 | 96.7 | 96.7 | 86.7 | 96.7 | 96.7 |
| core 2.5 | 96.7 | 96.7 | 96.7 | 96.7 | 96.7 | 96.7 |
| L-shaped 1.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| L-shaped 1.25 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| L-shaped 1.5 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| L-shaped 2.5 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| tiny 1.0 | 66.7 | 66.7 | 66.7 | 66.7 | 66.7 | 66.7 |
| tiny 1.25 | 66.7 | 66.7 | 66.7 | 66.7 | 66.7 | 66.7 |
| tiny 1.5 | 66.7 | 66.7 | 66.7 | 66.7 | 66.7 | 66.7 |
| tiny 2.5 | 66.7 | 66.7 | 66.7 | 50.0 | 66.7 | 66.7 |

**Table 3. Paired comparison of joint with the sequential methods**

| other method | level | only joint | only other | both | neither | sign test p | mean points joint - other, both complete |
|---|---|---|---|---|---|---|---|
| seq_quality | all | 0 | 0 | 156 | 12 | 1.0000 | +0.3 (n=156) |
| seq_quality | 1.0 | 0 | 0 | 39 | 3 | 1.0000 | +0.1 (n=39) |
| seq_quality | 1.25 | 0 | 0 | 39 | 3 | 1.0000 | +0.3 (n=39) |
| seq_quality | 1.5 | 0 | 0 | 39 | 3 | 1.0000 | +0.0 (n=39) |
| seq_quality | 2.5 | 0 | 0 | 39 | 3 | 1.0000 | +0.9 (n=39) |
| seq_cheapest | all | 0 | 0 | 156 | 12 | 1.0000 | +1.0 (n=156) |
| seq_cheapest | 1.0 | 0 | 0 | 39 | 3 | 1.0000 | +0.3 (n=39) |
| seq_cheapest | 1.25 | 0 | 0 | 39 | 3 | 1.0000 | +1.8 (n=39) |
| seq_cheapest | 1.5 | 0 | 0 | 39 | 3 | 1.0000 | +0.7 (n=39) |
| seq_cheapest | 2.5 | 0 | 0 | 39 | 3 | 1.0000 | +1.1 (n=39) |

Only joint = cases that joint completes and the other method does not. The sign test is exact and two-sided on the cases where exactly one of the two completes. Points are those of the best proposal of each method.

**Table 4. Random placement against joint at budget level 1.5**

| measure | random | joint |
|---|---|---|
| cases (joint has a proposal) | 39 | 39 |
| layouts | 390 | - |
| violation rate: layouts with any violation of H3-H6, % | 75.6 | 0.0 |
| layouts that pass the full validator, % | 24.4 | 100.0 |
| layouts with every required slot filled, % | 100.0 | 100.0 |
| mean items placed | 2.85 | 2.85 |
| mean score, points without the style family | 54.5 | 86.1 |

Random places the products of the best joint proposal of the same case, 10 layouts per case. Score is the engine's score with the style family left out for both columns, because a random layout has no taste, coherence or budget-use value; the engine's own points of the joint proposal include that family. For joint the violation rate is the share of cases whose best proposal fails the validator, and the layout rows are its cases.

**Table 5. Ablations against joint**

| method | cases | complete % | mean proposals | mean diversity | mean rejected after assignment | only joint | only method | sign test p | mean points joint - method, both complete |
|---|---|---|---|---|---|---|---|---|---|
| joint | 168 | 92.9 | 2.73 | 0.815 | 0.04 | - | - | - | - |
| greedy | 168 | 90.5 | 0.90 | - | 0.00 | 4 | 0 | 0.1250 | +2.5 (n=152) |
| no_lns | 168 | 92.9 | 2.73 | 0.816 | 0.04 | 0 | 0 | 1.0000 | +0.2 (n=156) |
| no_niche | 168 | 92.9 | 2.52 | 0.615 | 0.04 | 0 | 0 | 1.0000 | +0.1 (n=156) |

greedy is joint with beam 1, niche cap 1 and no large neighbourhood search; no_lns is joint without it; no_niche has the niche cap equal to the beam. Mean diversity is over the cases with at least two proposals.

**Table 6. Elapsed time of joint (sequential pass)**

| purpose | runs | median ms | p95 ms | max ms | p95 < 2 s (NFR-02) | p95 < 10 s (NFR-08) |
|---|---|---|---|---|---|---|
| bedroom | 56 | 95 | 343 | 467 | yes | yes |
| living_room | 56 | 36 | 456 | 677 | yes | yes |
| office | 56 | 45 | 387 | 863 | yes | yes |
| all | 168 | 54 | 387 | 863 | yes | yes |

One run per case, one at a time on an otherwise idle machine, timed around the whole engine call including the shortlist. Times are the only numbers that change between runs.

Machine of the timing pass: 8 logical CPUs, go1.26.8, linux/amd64.

## Observations

- Share of complete cases over all levels: joint 92.9 %, seq_quality 92.9 %, seq_cheapest 92.9 %, greedy 90.5 %, no_lns 92.9 %, no_niche 92.9 % (Table 1).
- At budget level 1.0: joint 92.9 %, seq_quality 92.9 %, seq_cheapest 92.9 %, greedy 92.9 %, no_lns 92.9 %, no_niche 92.9 % (Table 2a).
- At budget level 1.25: joint 92.9 %, seq_quality 92.9 %, seq_cheapest 92.9 %, greedy 92.9 %, no_lns 92.9 %, no_niche 92.9 % (Table 2a).
- At budget level 1.5: joint 92.9 %, seq_quality 92.9 %, seq_cheapest 92.9 %, greedy 85.7 %, no_lns 92.9 %, no_niche 92.9 % (Table 2a).
- At budget level 2.5: joint 92.9 %, seq_quality 92.9 %, seq_cheapest 92.9 %, greedy 90.5 %, no_lns 92.9 %, no_niche 92.9 % (Table 2a).
- In the core rooms over all levels: joint 96.7 %, seq_quality 96.7 %, seq_cheapest 96.7 % (Table 2b).
- In the L-shaped rooms over all levels: joint 100.0 %, seq_quality 100.0 %, seq_cheapest 100.0 % (Table 2b).
- In the tiny rooms over all levels: joint 66.7 %, seq_quality 66.7 %, seq_cheapest 66.7 % (Table 2b).
- At budget level 1.0, 28 of 42 rooms have a budget below C_min with every price rounded up to 1 000 KZT (column cmin_rounded_kzt of results.csv); the assignment solves these with its 10 KZT step.
- Against seq_quality over all levels, only joint completes 0 cases and only seq_quality completes 0 (sign test p = 1.0000); both complete 156 and neither 12 (Table 3). Over the 156 cases both complete, the mean points of joint minus seq_quality is +0.3.
- Against seq_cheapest over all levels, only joint completes 0 cases and only seq_cheapest completes 0 (sign test p = 1.0000); both complete 156 and neither 12 (Table 3). Over the 156 cases both complete, the mean points of joint minus seq_cheapest is +1.0.
- random has valid = 0 in 39 of 42 cases (Table 1).
- valid = 100 % for every method other than random (Table 1).
- Share of complete cases of joint and its ablations: joint 92.9 %, greedy 90.5 %, no_lns 92.9 %, no_niche 92.9 % (Table 5).
- At level 1.5, 75.6 % of the random layouts violate at least one of H3-H6 and 24.4 % pass the full validator; they place 2.85 of the 2.85 items of the joint proposal on average and score 54.5 points against 86.1 for joint, both without the style family (Table 4).
- Over all 168 joint runs the median is 54 ms, the 95th percentile 387 ms and the maximum 863 ms; the 95th percentile is under 2 s: yes, under 10 s: yes (Table 6).

## Threats to validity

- One store, one catalogue snapshot; the quality score of a product is a price proxy until the taste model exists, so "quality first" means "the most expensive products the budget allows".
- Rooms are synthetic.
- The sequential baselines share our search and scorer; they isolate the effect of deciding the products first, not the effect of a weaker placer.
- The delivery rule H8 is a conservative screen that removes many sofas for a 900 mm door. It applies to every method, but a bundle that is fixed before the geometry cannot choose around it.
- C_min is computed from the shortlist, and the assignment rounds every price up to 1 000 KZT, and repeats with a step of 10 KZT only when the coarse one does not fit.
- The 42 rooms are one draw of one generator. The sign test treats the cases of one room at different budgets as independent pairs, which they are not; the p-values are indicative.
- Random is the most favourable reading of baseline B2: it takes the products of the best joint proposal, so budget and delivery cannot fail, and it is reported by its best layout in table 1.
