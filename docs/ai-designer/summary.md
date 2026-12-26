# AI designer for Arca - chat summary, council and decision

Date: 2026-11-03. "AI designer" here means the part of Arca that designs a room (and later a home): it picks the furniture set and arranges it.

Sources read:

- claude.ai: "AI-powered room and home design with extensive furniture options" (27 Sep), "Parametric digital twin proxy system for furniture 3D modeling" (27 Sep), "Ограничения ИИ в дизайне мебели" (2-3 Oct), "Furniture designer AI approaches" (11 Oct).
- ChatGPT: "AI for 3D Furniture Design" (24 Jun, 11 Sep).
- Claude Code sessions in this repo (layout CSV export, `layout_run.svg`, mebel.kz catalog) and the repo docs (`proposal`, `requirements`, `architecture`, `literature-review`, `evaluation-plan`) and code (`layout.py`, `recommender.py`, `geometry.py`, `store_catalog.py`).
- Codex: no local Codex chat was about this topic.
- Council: 5 Codex agents (read-only), each with one lens. Raw answers are in [`council/`](council/).

---

## 1. What all your chats already agree on

1. **Do not let one AI do everything.** Split the work: understand the room, search the catalog, plan, place, check style, render. Every chat (Claude, ChatGPT, your own ADR-3) says the same thing.
2. **The LLM never outputs coordinates.** It is good at taste and meaning, bad at geometry. It outputs *what goes in the room and how things relate* (a scene graph: "nightstand beside bed", "sofa faces TV"). A deterministic solver turns that into exact positions and guarantees validity. References: Holodeck, LayoutGPT, InstructScene.
3. **Rules plus optimisation first, AI on top later.** Merrell 2011 and Make it Home (cost function, simulated annealing) need no data and are explainable. Trained models (ATISS, DiffuScene on 3D-FRONT) are a later ML project, not the base.
4. **The catalog is searched, never shown to the model.** Hard filters (fits the room, price, in stock), then CLIP-style embeddings, then a shortlist of 20-50 per slot for the AI to choose from. This scales to a million items.
5. **The set must match as a whole.** Ten items that are each "modern" do not automatically look good together. Score the set (embeddings, palette, materials, store collections).
6. **Uniqueness comes from the brief, not from free generation.** Image generators give style freedom but invent furniture you cannot buy. Catalog gives reality. Individual style comes from rich item metadata, a user taste brief, composition rules, and "generate 5-10 options, then rank".
7. **Your layered idea (Oct 3) is good:** room shell -> large furniture -> textiles and light (rug, curtains, lamps, bedding; this layer most decides "cosy vs empty") -> decor (pictures, plants) -> small details. Rules for it:
   - reserve space for later layers in the earlier ones, or the rug and plant will not fit;
   - decor uses anchors ("on surface X", "on the wall above Y"), never coordinates;
   - one fixed brief is shared by all layers; priority is hard constraints > user request > what the system infers from the scene;
   - randomness only inside an already suitable set, only for small items;
   - allow a step back if a layer does not fit, and do a final "too busy / empty corner / focal point" pass.
8. **Per-item placement metadata matters more than pretty meshes:** footprint, height, which side is the front, clearance zones (chair pull-out, wardrobe doors), and placement rules (against a wall, in a corner, on top of something). Design this schema now; adding it to 100k items later is painful. (FR-30 already asks for it.)
9. **3D assets:** part-aware parametric templates (a sofa is base + arms + back + legs), not one stretched box per archetype. Pick parts from attributes that a vision model extracts. Use a library of tileable PBR materials, not textures projected from one photo. Group colour variants into one shape family. Check each model against the photo and fall back to image-to-3D for unusual items. Show 2D first, build 3D on demand and cache it, and label it "approximate 3D preview".
10. **Web:** the AI returns layout JSON, React Three Fiber only renders it. Use 1 unit = 1 m, and keep a design mode (orbit, edit) separate from a walk mode (WASD).

Questions the chats asked and you never answered (the repo answers them):

- *Does the user give a furniture list, or does the system choose?* The system chooses (FR-05), and the user can lock or swap items.
- *Own room, or a store making inspiration rooms?* A home user designing their own room.
- *Free text, reference pictures or a form?* Form first, free text optional (UC-10, Could).

Where the code is today: a greedy rule-based `layout.py` (guideline score per candidate, AABB, 90-degree turns), a rule recommender (style 50 / size 30 / price 20, top 3 per category, budget bundle), a mebel.kz parser with keyword style guessing, and a `layout_run` CSV plus SVG floor plan.

---

## 2. Council: what all 5 agents found

All five agreed on these points:

- **Biggest weakness: selection and placement are separate.** `recommender.py` picks a bundle first, then `layout.py` may fail to place it. A better ranker will not fix a set that cannot be arranged. Fix: search products and positions **together**, so a smaller sofa can be swapped in instead of reporting "did not fit".
- **The guarantees are not fully implemented yet.** `geometry.py` checks bounds, overlap and the door zone, but has no window zone (FR-39) and no connected-walkway check (FR-40). In `layout.py` the walkway is only a soft penalty. A solver only guarantees what it checks. Build these first: a 5 cm occupancy grid, obstacles inflated by 30 cm, and every door connected to every item's front zone.
- **Instance IDs:** two nightstands of the same product must be separate instances, and the IDs must survive save and load.
- **Report validity and completeness separately.** An empty layout is "valid" but not useful. A timeout does not prove that no layout exists.
- **Scores and explanations come from measured solver terms**, never from the LLM's opinion. An LLM may phrase the text, but it cannot invent the facts.
- **Do not train an end-to-end scene or diffusion model for the diploma**, and do not build a photorealistic image generator.
- **Whole home stays a later extension.** It is out of scope in `proposal.md` and `requirements.md`. When it comes, solve each room separately and share a budget ledger.

Inconsistencies in your docs that the council found (checked):

- FR-40 requires walkways in *every* layout, but `evaluation-plan.md` accepts clearance in ">= 95 % of rooms" and "<= 5 % violations". Choose one.
- Layout time is 10 s (NFR-08); 2 s is the recommendation target (NFR-02). Name both correctly in the defence.

Each member's #1 pick:

| Lens | #1 pick | Do NOT |
|---|---|---|
| Solver | Beam search over functional groups (bed + nightstands, sofa + table + TV), products and positions together | Let a high beauty score outweigh a collision or a blocked path |
| Generative AI | Learned room patterns mined from 3D-FRONT (CPU only), LLM as optional language input | Train an end-to-end diffusion designer |
| Recommendation | CLIP vs SigLIP zero-shot style features plus a CP-SAT budget knapsack for the whole set | Fine-tune a large scene model before the catalog and the checks work |
| Product / UX | A guided brief, then 3 complete proposals with named trade-offs ("more storage", "more open", "cheaper") | Build a photoreal image generator |
| Contrarian | A room-archetype library plus joint beam search, with "generate many and rank" added later | Train a scene-generation model |

Four of the five arrive at the same core idea from different directions: **room patterns + joint search over products and placement + a hard validator + 3 different proposals.**

---

## 3. Final decision (recommended)

**Pattern-guided joint designer.** One pipeline, each layer does one job:

```
Brief            form (+ optional LLM: free text -> structured brief, user confirms)
  -> Program     room pattern / scene graph: roles, counts, relations, reserved zones
                 (authored JSON patterns first; LLM may pick or edit a pattern; 3D-FRONT later)
  -> Candidates  per role: top-K from CLIP/SigLIP + filters, always including cheaper and smaller
  -> Joint search  beam search over (product choice x group placement), budget as a hard limit
  -> Validator   bounds, overlap, door swing, window zone, 60 cm connected walkways (hard)
  -> Proposals   3 different valid rooms, each with a 0-100 score breakdown and real explanations
  -> Refine      keep product / lock position / cheaper / smaller / similar -> local repair
  -> (later)     textiles and light layer, then decor on anchors; whole-home budget ledger
```

Why this one:

- It fixes the real current failure (a set that cannot be placed) instead of polishing ranking.
- It keeps ADR-2 and ADR-3: the AI proposes, the solver guarantees. It works with no LLM, no GPU and no training data.
- It meets FR-38 to FR-44 directly: valid layouts, relations by construction, 3 alternatives, a score with explanations, and lock-and-rearrange.
- It is a clear diploma experiment: greedy (today) vs joint beam search, measured on the 30-room benchmark (validity, completeness, relations, diversity, time) plus blind user preference.
- It leaves room for the "smart" parts later (LLM brief, learned patterns, VLM critic) behind the same scene-graph interface.

Order of work:

1. **Validator first:** window zone, occupancy-grid walkways, instance IDs. Without these, no "100 % valid" claim holds.
2. **Six room patterns** (living room, bedroom, home office x 2) as JSON.
3. **Joint beam search** in `layout.py` with substitutions (start with beam width about 20), keeping greedy as the fallback and the baseline.
4. **3 proposals + score breakdown + explanations** in the UI.
5. **Lock / cheaper / smaller -> repair.**
6. **CLIP/SigLIP style features** to replace `guess_styles` (Tamerlan's part, DIP-28), and a CP-SAT knapsack if the budget is often tight.
7. Only then: LLM brief, decor layers, VLM critic, learned patterns.

Demo for the commission (contrarian's advice): show 3 alternatives -> lock the sofa -> lower the budget -> regenerate -> the explanation says what changed and why.

---

## 4. All the options, for thinking

| # | Option | What it is | Good at | Weak at | Cost (student team, no GPU) |
|---|---|---|---|---|---|
| A | **Patterns + joint beam search** (recommended) | Authored room patterns, search products and positions together | Fixes "set does not fit", relations by construction, fast, explainable | Pattern coverage; rooms can look similar | 2-3 weeks |
| B | Multi-start simulated annealing | Random valid starts, local moves (move, rotate, swap, substitute) | Explores outside templates, classic literature (Make it Home) | Results depend on the seed, harder to explain | 2-4 weeks |
| C | CP-SAT joint model (OR-Tools) | Selection booleans + no-overlap-2D + budget in one model | Exact budget and counts, provable optimum for small rooms | Walkway connectivity is hard to model; native dependency in Go | 3-5 weeks |
| D | LLM scene-graph compiler (Holodeck style) | LLM turns "reading corner, no TV, under 600k" into roles and relations; the solver places | Understands free text, activities, exclusions; Russian input | API cost, latency, weak Kazakh; must have a fallback | +1-2 weeks on top of A |
| E | Direct LLM coordinates + validator repair | LLM places items, the validator returns errors, 1 repair try | Cheap experiment; could disprove the need for complexity | Numeric mistakes, unstable; Holodeck found relations beat coordinates | 3-5 days (as an experiment) |
| F | Learned patterns from 3D-FRONT | Mine co-occurrence, offsets and orientations from about 19k designed rooms | Replaces hand-tuned rules with observed design data, CPU only | Dataset licence, category mapping work, bias | 2-3 weeks |
| G | Generate many, rank, optional VLM critic | 12 seeded candidates, keep valid ones, pick 3 by quality + diversity; a vision model reviews the top-down image + photos | Variety; "designer eye" for style | Runtime multiplies; a box plan shows little about style | 1-2 weeks |
| H | Curated room capsules | About 15 recipes (style x room type) with palette and reference products; swap in real items | Strong, coherent style direction; good explanations | Repetitive; fails when the catalog lacks matches | 1-2 weeks + designer review |
| I | Small compatibility model | About 600 labelled pairs (sofa-table, bed-nightstand), logistic regression on embedding features | "Match my existing sofa", set coherence | Annotation work; learns the annotator's taste | 2-3 weeks |
| J | Layered decor pipeline (your idea) | Shell -> large -> textiles/light -> decor -> details, anchors not coordinates | Makes rooms feel lived-in, not empty | Needs a decor catalog and models in the same scale | Later phase |
| K | Train ATISS / DiffuScene | An autoregressive or diffusion layout model | Layouts look like a real designer's | GPU, data cleaning, still collides, hard to steer | Too big for the diploma (good ML side project) |
| L | Whole-home workspace | HomeProject: rooms + shared style + budget ledger, approve room by room | Real purchase plan for a flat | Out of scope now; doubles the project | Several weeks, after A works |

Combinations that make sense: **A + D** (language input), **A + G** (variety), **A + H** (style), **A + F** (data-driven patterns, a strong research angle for the thesis).

Things to stop or avoid:

- Treating collisions or blocked walkways as penalties that a good score can outweigh.
- Calling a layout "valid" while window and walkway checks do not exist yet.
- Letting `guess_styles` labels be the ground truth for nDCG.
- Starting whole-home or photoreal rendering before one room works end to end.
