# AI Service: RAG-Enhanced Qwen Recommendations

**Task:** DIP-29 · **Branch:** `DIP-29-aula-qwen-rag` · **Status:** functional vertical slice, December 2026

This document covers the Python AI service in [`ai/`](../ai) and its connection to the MVP planner in [`frontend/app/`](../frontend/app). The service is a **domain-specialized, retrieval-augmented Qwen system**. Qwen3-4B-Instruct-2507 is used as released. It has **not** been fine-tuned, and no language model was trained.

## 1. Status at a glance

| Area | Status | Notes |
|------|--------|-------|
| Qwen intent extraction (EN, RU) | ✅ Implemented, live-tested | Structured JSON through llama.cpp's JSON-schema mode |
| Kazakh requests | 🧪 Experimental | Detected and answered with Kazakh templates. 92% of 60 composed test requests are read fully right (§11). No native speaker has checked the wording |
| Multilingual retrieval (E5) | ✅ Implemented, live-tested | `intfloat/multilingual-e5-small`, ONNX Runtime, CPU |
| Persistent vector index | ✅ Implemented | SQLite, exact cosine search, behind an interface for pgvector |
| Reading the words of a request | ✅ Implemented, live-tested | Rules give each piece its own colour, material and style, and understand "not white" (§4) |
| Catalogue grounding and ranking | ✅ Implemented, live-tested | Only indexed products are returned, unchanged |
| Deterministic fit, budget and layout checks | ✅ Implemented | Go core, `core/internal/arrange` (§7) |
| Grounded explanations | ✅ Implemented | Qwen selects verified facts. Code writes the text |
| FastAPI endpoints | ✅ Implemented | Health, model health, recommendations, catalogue, product lookup, layout |
| Frontend integration | ✅ Implemented | AI panel, real products in 3D, 2D, editor and saves |
| Doors and windows in the planner | ✅ Implemented | Edited per wall, drawn in 3D and 2D, enforced by the planner and the service (§9) |
| Automatic arrangement | ✅ Implemented | **Arrange** lays out every piece through `/v1/layout`, with optional Qwen instructions and Undo (§9) |
| Catalogue without AI | ✅ Implemented | Search the marketplace snapshot by the words of the request and by meaning, no Qwen call (§5) |
| Market.kz catalogue | ⛔ Blocked | Adapter ready. No authorized export yet (see §6) |
| Mebel.kz catalogue | Default store | 4,084 products collected on 23 October 2026 |
| LifeDeco.kz catalogue | Selectable store | 16 listings with dimensions and prices collected on 22 December 2026 |
| Placement model | ✅ Implemented | Learned from 24,428 rooms laid out by interior designers. On unseen rooms 81.9% of pieces land where the designer put them, against 48.3% with rules alone (§7) |
| Renovation estimate | Implemented | Editable Astana finishing rates for a room or the whole flat |
| ProcTHOR-10K layouts | ✅ Implemented | 10,000 procedurally generated houses: 104 aggregated pair patterns indexed for retrieval |
| SIMMC Furniture, SIMMC 2.0 | ✅ Partial | 40 turns each indexed |
| 3D-FRONT, 3D-FUTURE, InstructScene | ⛔ Not used | Team decision: replaced by ProcTHOR-10K (layouts) and ABO (3D models). Adapters removed (§6) |
| Generic 3D models in the planner | ✅ Implemented, opt-out | 130 Amazon Berkeley Objects models (CC BY 4.0) for all 10 categories, scaled to catalogue sizes, and 41 pieces of decor that are not for sale, labelled and credited (§9) |
| Spatial wishes ("next to the window") | ✅ Implemented | Soft preferences during placement |
| Floor plan recognition (CNN + OCR) | 🧪 Experimental | Our own network finds walls, doors, windows, rooms and the scale. Printed sizes read by OCR refine it. On real test drawings the typical size error without any text is 4%, against 93% for the ready-made network used before. Rooms, doors and windows prefill the analyzer for the user to confirm (§9a) |
| Evaluation of request reading, offers, ranking and plan recognition | ✅ Implemented | Measured against simple baselines on unseen test data (§11) |
| LoRA/QLoRA fine-tuning of the language model | 📋 Not done | §13 |

## 2. Architecture

```
Browser (React planner)
   │  POST /v1/recommendations {query, room, budget, style, category, existing[]}
   ▼
core/ (Go, :8080) ─── the only public address: layouts, checks, designs, the /api catalogue;
   │                  forwards requests that need a model
   ▼
ai/api.py (:8001) ─── FastAPI adapter, internal
   │
   ▼
ai/service.py ── orchestration
   ├─ ai/provider.py   Qwen client: intent extraction, reason selection, advice
   ├─ ai/lexicon.py    language detection; colour, material, style normalization (EN/RU/KK)
   ├─ ai/index.py      E5 embeddings + persistent vector index (four collections)
   ├─ ai/ranking.py    hard filters, cosine similarity, verified attribute matches
   └─ ai/geometry.py   asks the Go core to place and check pieces (/v1/arrangements, /v1/checks)

Offline: ai/ingest.py ← ai/catalog.py (Market.kz / Mebel.kz / LifeDeco.kz snapshots)
                      ← ai/datasets.py (ProcTHOR-10K, SIMMC, SIMMC 2.0)
                      ← ai/knowledge.json (project design guidance)
```

Model inference, retrieval, marketplace import, ranking, geometry and the HTTP API live in separate modules. The service follows the split in [architecture.md](architecture.md): a Python AI service behind the Go core API. The two call each other: the core forwards language and image requests to Python, and Python asks the core to place furniture. Python is only needed for models. Without it, the core still answers layouts, checks, designs and the `/api` catalogue.

### Request workflow

| Step | Who decides | Module |
|------|-------------|--------|
| 1. Receive the request and the current room, including placed pieces | — | `api.py` |
| 2. Extract intent: room type, dimensions, categories and quantities, budget, colours, materials, style, spatial wishes, existing furniture, constraints, missing information | Qwen proposes | `provider.extract` |
| 3. Fix the language from the script. Drop numbers the user never wrote. Drop implausible dimensions | Code | `provider.extract`, `lexicon.detect_language` |
| 4. Check conflicts with planner settings (room size, height, category filter, style) and missing categories. If any, return one clarifying question | Code | `service.clarification` |
| 5. Retrieve design, spatial and dialogue knowledge, with provenance | Code | `service.retrieve`, `index.search` |
| 6. Rank catalogue products per requested category after hard filters | Code | `ranking.rank` |
| 7. Place pieces, as a set when possible, else individually. Verify every placement | Code | `service.bundle`, `geometry.arrange`, Go `internal/arrange` |
| 8. Select which verified facts explain each offer, and an optional design tip | Qwen proposes | `service.explain` |
| 9. Write reasons from fixed templates filled with catalogue values | Code | `service.verbalize` |

Planner settings and explicit request values are authoritative. Qwen's output never overrides them.

## 3. Model selection and hardware

| Item | Choice |
|------|--------|
| Model | **Qwen3-4B-Instruct-2507**, GGUF, **Q4_K_M** quantization (2.49 GB, 4.02 B parameters) |
| Runtime | **llama.cpp** `llama-server`, Vulkan build, OpenAI-compatible API |
| Context | 8,192 tokens configured (the model supports far more) |
| Decoding | Temperature 0, JSON schema enforced by the server (`response_format.json_schema`, strict) |
| Alternative runtime | Ollama, through `AULA_PROVIDER=ollama` (code path covered by mock tests, not run live) |

**Development machine:** Intel Core i7-13620H, NVIDIA RTX 4070 Laptop GPU with 8 GB VRAM, 16 GB RAM. All layers run on the GPU (`-ngl 99`).

**Why this model.** The 4B model in 4-bit quantization fits in 8 GB of VRAM with room for the context. It follows JSON schemas reliably and handled the English and Russian test requests correctly. The *Instruct-2507* variant answers without a separate reasoning phase, which keeps latency low. Larger Qwen models would not fit this GPU with a useful context. A CPU-only machine can run the same GGUF more slowly. Do not assume a GPU is present: raise `AULA_TIMEOUT` on slower machines.

**Measured latency** on the development machine: about 3–6 s for a warm recommendation request (two Qwen calls). The first request after start-up takes about 14 s because the E5 model loads.

**Embeddings.** `intfloat/multilingual-e5-small` (384 dimensions), exported to ONNX and run on CPU with ONNX Runtime. Queries use the `query: ` prefix and documents use `passage: `, as the model card requires. Input is truncated to 256 tokens. The pinned revision is stored with every vector, so vectors from another encoder are ignored.

## 4. What Qwen may and may not do

Qwen **may** extract requirements from text and choose which verified facts to show. It may write one sentence of design advice from retrieved knowledge.

Qwen **may not** create products, prices, dimensions, links, availability or placements. The code enforces this:

- Extraction returns the `Extracted` schema only. Unknown fields or categories fail validation.
- The model decides which pieces are wanted. The words decide what they look like. [`ai/wording.py`](../ai/wording.py) finds the names of furniture, colours, materials and styles by their place in the sentence, in English, Russian and Kazakh, and gives each piece the look written next to it. A detail the model forgot is restored, and one it made up is dropped.
- "Not white" is something to avoid (`intent.avoid`), not a wish for white. Such products are left out when their listing shows it.
- Furniture aula does not have, such as a dining table or a rug, never turns into a similar piece. The planner is told that it is not in the catalogue. For a plain "table" the service asks which one.
- The language comes from the script of the request (`lexicon.detect_language`). The earlier build let Qwen classify the language and labelled a Russian request as Kazakh.
- When the words name exactly one piece and the model returns another one, the named piece wins. Without a name ("somewhere to put my books") the model decides alone.
- Dimensions and budgets are kept only if the request contains digits, and dimensions only within 1–50 m. An amount written in the request, such as `300,000 tenge`, `до 550 тысяч` or `1,2 млн ₸`, is parsed by a regular expression and takes precedence over the model's number.
- Explanations are reason **codes** (`space`, `budget`, `category`, `color`, `material`, `style`). Codes that an offer's facts do not support are dropped. The visible text comes from fixed templates filled with catalogue values.
- The design tip is discarded if it contains digits, links, currency words or more than 240 characters. The interface labels it "based on retrieved examples, not a verified rule".
- The reply format asks for exactly one list of reasons per offer. Without that, the model wrote a single list when several offers had the same facts, and its reasons and tip were lost in 28 of 42 answers to tuning requests. Now they are lost in none of the 42.
- If an explanation fails, the service shows all verified facts and adds a warning. If extraction fails or times out, the request returns HTTP 503 with an actionable message. Recommendations are never invented as a fallback.

## 5. Retrieval-augmented generation

### Collections

| Collection | Purpose | Sources indexed now |
|------------|---------|---------------------|
| `design` | Furniture and interior design knowledge | 4 project guidance notes ([`ai/knowledge.json`](../ai/knowledge.json)) |
| `spatial` | Spatial relationships and layout patterns | 104 ProcTHOR-10K pair patterns from 33,590 rooms |
| `dialogue` | Furniture shopping dialogues | 40 SIMMC turns, 40 SIMMC 2.0 turns |
| `catalog` | Kazakhstan furniture catalogue | 4,084 Mebel.kz products |

Each document keeps `source`, `source_id` and a `kind`: `project-guidance`, `aggregated-procedural`, `human-wizard-of-oz` or `simulated-human-paraphrased`. Responses return these references. The planner lists them under "Retrieved knowledge".

**ProcTHOR patterns.** `ai.ingest procthor .aula\procthor` reads all 10,000 ProcTHOR-10K houses (train, val and test). Each object id names its room, and object types map to planner categories (`Sofa` → sofa, `TVStand` → TV stand, `SideTable` in a bedroom → nightstand, and so on). For each room type it counts the rooms that contain both pieces of a pair, and how often one faces the other. Facing comes from the object's own rotation: in Unity's convention 0° faces +z, and a piece faces another when the direction to it lies within 45° of its front. A pair is kept when it occurs in at least 20 rooms, for example "living room layouts: 5596 of 10714 procedurally generated ProcTHOR living rooms contain a sofa and a tv stand. In 3621 of them the sofa faces the tv stand."

These houses are **procedurally generated** by ProcTHOR's sampler, not designed or measured rooms. The text and the planner say so. Coffee tables are rare in them (118 of 10,714 living rooms), so the coffee-table spacings below keep the prototype constants.

Retrieved arrangements are **examples**, not ergonomic rules. A pattern adds a note to a placement ("pair found in 5596 of 10714 ProcTHOR living rooms"). It never makes a placement valid.

### Index

[`ai/index.py`](../ai/index.py) stores documents in one SQLite table: `docs(source, source_id, collection, text, metadata, vector, encoder)`, keyed by `(source, source_id)`. Search is exact cosine similarity over the filtered rows (collection, source, category). For 4,084 products that takes milliseconds, so an approximate index is unnecessary.

Each import replaces one source in a single transaction. A failed or empty import leaves the previous snapshot in place. The `Index` class exposes `replace`, `counts`, `get`, `search` and `drop` (`ai.ingest <source> --drop` removes a source). A pgvector implementation of those methods can replace it later without changing the service ([database-schema.md](database-schema.md) already plans `item_embeddings`).

### Catalogue ranking

1. Hard filters: the configured source, the requested category, not listed as unavailable, price within the remaining budget, a footprint and height that fit the empty room in some orientation, and nothing the shopper ruled out.
2. Similarity: cosine similarity between the E5 vector of the request and the product text. English requests are expanded with Russian category and attribute words, such as `sofa beige диван бежевый`, because listings are in Russian.
3. Preferences: +0.2 for each colour, material or style that the catalogue confirms. The listing's own field counts first. A word in the listing title counts when the field is empty, and the reason says so ("Material · velour (from the listing title)").
4. Style estimate: Mebel.kz lists no styles. A colour or material in the title that suggests the requested style adds +0.1. The words are those of the planner's style filter (`STYLE_HINTS`; a test compares the two tables), and the reason calls it an estimate: "Its colour or material suits the loft style. The listing does not name a style."
5. Misfiled listings: Mebel.kz files consoles and office drawer units under desks (82 of 299), and some display cabinets under wardrobes. A listing whose own title names another piece comes after all others and no longer claims to match the requested type (`STRAY`), unless the shopper names that piece.
6. Unknown attributes are never treated as matches. Without any hint, a requested style appears as "Not confirmed by the listing: style". Such a product is not excluded. Excluding it would have emptied most styled searches.

**Catalogue search without the language model.** `GET /v1/catalog` uses the same rules (`service.browse`). A named piece limits the list to its kind, a price in the text caps it, colours, materials and styles move listings up, and "not white" leaves white ones out. Two pieces in one sentence take turns. A request for furniture aula does not have, such as a dining table, returns an empty list instead of the nearest thing in meaning. When the words say nothing, meaning alone decides, as before.

[`ai/lexicon.py`](../ai/lexicon.py) maps English, Russian and Kazakh words to canonical keys, so `beige`, `бежевый`, `бежевого` and the catalogue's `Бежевый` compare equal. A stem matches only with an ordinary ending. For example, `сер*` matches `серый` but not the model name `Серена`, and `мех*` matches `меховой` but not `механизм`.

## 6. Data sources and integration status

No dataset is called integrated unless its records were processed. Counts are records accepted by the ingestion code from local files.

| Source | Access and licence | Processed here | Status |
|--------|-------------------|----------------|--------|
| **Market.kz** | The HTTPS certificate failed hostname verification, so authorized public access could not be confirmed. No scraping was attempted | — | ⛔ Blocked. Adapter for a legitimately obtained JSON, JSONL or CSV export is ready and tested. It stays the configured default (`AULA_SOURCE=market_kz`) |
| **Mebel.kz** | Existing team pipeline (`pipeline/`) | 4,084 products from `pipeline/data/mebel_kz.json` | Default store with the original snapshot |
| **LifeDeco.kz** | [Store](https://lifedeco.kz/) listings linked in each CSV row | 16 products in `pipeline/data/lifedeco_kz.csv` | Limited sample. Stock is unconfirmed. Seller images are linked where available. |
| **ProcTHOR-10K** | Apache-2.0 (`allenai/procthor-10k` and `allenai/procthor`). Houses at commit `4391935`, asset sizes from `asset-database.json` at commit `53d5bd4` | All 10,000 houses, 33,590 rooms (14,446 bedrooms, 10,714 living rooms, 6,435 kitchens, 1,995 bathrooms), none rejected | ✅ Implemented. 104 pair patterns. **Procedurally generated** houses, labelled as such |
| **SpatialLM-Dataset** | CC BY-NC 4.0, Manycore Research. Pinned revision `ab8de098`, archives checked by sha256 ([`ai/fetch_spatiallm.py`](../ai/fetch_spatiallm.py)) | 26,049 furnished rooms for the placement model, 8,936 flats drawn as floor plans | ✅ Placement model and spacings (§7), floor plan training (§9a). Made by professional designers |
| **ResPlan** | Data CC BY 4.0 by the LICENSE file in its [repository](https://github.com/m-agour/ResPlan). Its Kaggle page names CC BY-NC-SA 4.0 | 15,676 flats drawn as floor plans | ✅ Floor plan training (§9a) |
| **CubiCasa5K** | CC BY-NC-SA 4.0 | 5,000 real drawings with annotated walls, doors, windows and rooms | ✅ Floor plan training (§9a) |
| **SIMMC Furniture** (SIMMC 1.0) | `CC-BY-NC-SA-4.0` | 40 turns indexed. The local dev file holds 4,827 usable furniture turns | ✅ Partial. Human-collected (Wizard-of-Oz) dialogues |
| **SIMMC 2.0** | `CC-BY-NC-SA-4.0` | 40 turns indexed. The local devtest file holds 2,060 usable furniture turns | ✅ Partial. Simulated dialogues paraphrased by humans. Fashion dialogues are skipped |
| **Amazon Berkeley Objects (ABO)** | CC BY 4.0, attribution "Amazon.com". Listings and 3D model metadata from the public S3 bucket | 171 GLB models (44 MB after optimising) picked from the 7,953 objects with 3D models | ✅ Generic 3D models in the planner (§9). Not indexed: ABO products are Amazon's, not Kazakhstan listings |
| **3D-FRONT, 3D-FUTURE, InstructScene** | 3D-FRONT and 3D-FUTURE need an approved application; InstructScene is derived from them | — | ⛔ Not used, by team decision. Replaced by SpatialLM-Dataset, ProcTHOR-10K and ABO. The adapters, fetch script and fixtures were removed; Git history keeps them |

**Licence consequence.** SIMMC, SIMMC 2.0, SpatialLM-Dataset and CubiCasa5K are non-commercial. They suit this diploma research. A commercial launch would need other permission, or an index without SIMMC and both trained models (the placement model and the floor plan network) retrained on data that allows it. ResPlan's own licence (CC BY 4.0) would allow it, but its Kaggle page contradicts that, so ask the authors first. ProcTHOR-10K (Apache-2.0) and ABO (CC BY 4.0, with attribution) allow commercial use. The catalogue and project guidance are unaffected.

### Normalized schemas

[`ai/schemas.py`](../ai/schemas.py) defines all records with Pydantic. Unknown fields are rejected.

- **`Product`** (catalogue): `id` = `"{source}:{external_id}"` (stable), `source`, `external_id`, `category` (10 categories), `subcategory`, `name`, `price_kzt` (integer > 0), `width`, `depth`, `height` (metres, 0.1–5), `material`, `color`, `style`, `description`, `url` (HTTPS on the store's own domain), `image_url`, `available`, `collected_at` (with time zone).
- **`Document`** (any collection): `collection`, `source`, `source_id`, `text` (≤ 4,000 characters), `metadata`.
- **`Piece`** (layout only): `id`, `category`, `width`, `depth`, `height`. A piece placed by size and kind, such as a demo sample that no catalogue lists.

### Units

The pipeline stores centimetres; the planner and the AI service use metres. [`ai/catalog.py`](../ai/catalog.py) reuses `pipeline/catalog_pipeline/normalize.py`: `to_cm` for units, and `check` for plausible sizes (10–500 cm) and prices. It then divides by 100, so 201 cm becomes 2.01 m. Rows with a missing or implausible dimension, a missing price or another store's link are rejected and counted by reason. Nothing is estimated.

## 7. Geometry and layout

Placement, spacing and validation live in the Go core, in [`core/internal/arrange`](../core/internal/arrange). [`ai/geometry.py`](../ai/geometry.py) is a client: it sends the room and the pieces to `POST /v1/arrangements` and saved positions to `POST /v1/checks`. The AI service therefore needs the Go core running, and there is one implementation of every rule.

All placements use the planner's conventions: metres, floor `[0, width] × [0, length]`, item origin at the floor centre of its footprint, and quarter-turn rotations. At 0° the front faces +z. **Positive turns are clockwise seen from above**, so 90° faces −x, matching `frontend/app/features/room/Scene.tsx` and the floor-plan marker. The solver and the older `/api` contract count turns the other way (90° faces +x). The Go handlers convert with `arrange.Flip`.

**Placement.** For every piece the solver lists legal positions: against each wall, at exact wall centres, corners and alignment points, beside related pieces, and on a grid. It keeps several spatially distinct partial arrangements and extends each of them. Each step favours complete placements, then compares scores. A score has three parts:

- **Placement model** (weight 1). A small network that ranks positions by where interior designers put the same kind of piece.
- **Rules** (weight 0.3). Soft penalties for blocking a door approach, an open passage or the working side of a desk or wardrobe, plus the measured spacings below.
- **Wishes.** Preferences that Qwen read from the request, such as "next to the window".

Hard limits always apply, whatever the score. Recommendation sets reserve enough budget for later pieces and try alternative products if the preferred set fails.

**Placement model.** [`ai/training/train_layout.py`](../ai/training/train_layout.py) trains a multilayer perceptron on [SpatialLM-Dataset](https://huggingface.co/datasets/manycore-research/SpatialLM-Dataset): rooms laid out by professional interior designers, with walls, doors, windows and furniture boxes in metres. 24,428 rooms were used for training, 976 for choosing settings and 645 for the test. The split follows the dataset, so no test flat was seen in training. Each input describes one position: distances to walls, doors and windows, the facing direction, and where every other kind of furniture stands relative to it. Training is a softmax over all legal positions of one decision, so the network learns to rank them. Half the examples are mirrored. The weights are 168 KB of JSON compiled into the Go binary. Go computes the features for training too (`core/cmd/layoutmodel samples`), so training and serving cannot drift apart.

**Result on the 645 test rooms** (1,543 pieces). One piece is removed from a designer's room and placed again:

| Piece | Decisions | Within 0.5 m, facing the same way: rules only | With the model |
|-------|-----------|------|------|
| Nightstand | 502 | 82.1% | **94.2%** |
| Bed | 375 | 29.9% | **83.7%** |
| Wardrobe | 208 | 25.5% | **83.7%** |
| Sofa | 99 | 24.2% | **66.7%** |
| Coffee table | 92 | 35.9% | **43.5%** |
| TV stand | 91 | 68.1% | **91.2%** |
| Armchair | 72 | 20.8% | **45.8%** |
| Office chair | 37 | 21.6% | **89.2%** |
| Desk | 34 | 38.2% | **67.6%** |
| Bookshelf | 33 | 39.4% | **72.7%** |
| **All** | **1,543** | **48.3%** | **81.9%** |

The median distance to the designer's position fell from 0.35 m to 0.10 m. "Rules only" is the previous solver's scoring. The rule weight was chosen on the validation rooms (0 to 1: 81.5, 81.9, 81.9, **82.5**, 81.8, 80.8%). This measures agreement with designers one piece at a time. It does not measure whole-room quality, and another position can be just as good. Rare pieces (desk, bookshelf, office chair) have few test cases.

**Validation** (`POST /v1/checks`) looks at every new piece independently of the solver: inside the walls, not taller than the room, clear of door swing squares and window clearance strips, and no overlap with placed or other new pieces.

**Windows.** Each window has a `sill` height (default 0). Only pieces **lower than the sill** may stand in the 0.5 m strip in front of it, so a coffee table or low TV stand can go under a window and a bookcase cannot. The planner applies the same rule.

**Spacing from data.** [`ai/layout_stats.py`](../ai/layout_stats.py) measures four spacings on the designers' training rooms and writes medians, quartiles and counts to [`spacing.json`](../core/internal/arrange/data/spacing.json). No room is stored. A measure needs at least 30 pairs.

| Spacing | Pairs | Designers' median | Hand-set before |
|---------|-------|-------------------|-----------------|
| Sofa front to coffee table edge | 2,822 | 0.34 m | 0.45 m |
| Armchair to coffee table, centres | 1,976 | 1.52 m | 1.2 m |
| TV stand to sofa, centres | 3,227 | 2.75 m | 2.8 m |
| Bed side to nightstand edge | 19,893 | −0.06 m, used as 0 | 0.05 m |

The solver never targets a negative gap, and overlaps stay invalid. The angle convention is checked on the data: 93.2% of TV stands face their nearest sofa. ProcTHOR-10K, used before, had only 7 sofa–table pairs and 23 armchairs. It now serves the retrieval index only.

**Relationships** such as "in front of sofa (mebel_kz:296368); distance 2.81 m (designers' rooms: median 2.75 m, 3227 pairs)" are computed from coordinates and the statistics file, not generated.

**Set versus individual results:**

- `validated_set`: all pieces were placed together and passed every check, within the remaining budget. The planner offers **Add set to room**.
- `individual`: each piece fits the current room on its own. They are alternatives and were not checked together.

## 8. API contract

Base URL: `http://127.0.0.1:8080`, the Go core. It answers `POST /v1/layout` itself when the request holds only `pieces` and no `instructions`, and forwards the other routes below to the AI service (`AULA_AI_URL`, `http://127.0.0.1:8001`). If that is not running they give `503` with "The AI service is not running." FastAPI's interactive documentation is at `http://127.0.0.1:8001/docs`. All bodies are JSON.

| Method and path | Purpose |
|-----------------|---------|
| `GET /v1/health` | Service status, model availability, index counts per source, `ready` flag |
| `GET /v1/health/model` | Qwen availability and check time |
| `POST /v1/recommendations` | Natural-language recommendation (below) |
| `GET /v1/catalog?q=&category=&max_price=&limit=&source=` | Search of one store without the language model (§5). The optional `source` also works in the recommendations JSON body. |
| `GET /v1/products/{source}:{external_id}` | Exact product lookup, for example to refresh a saved project |
| `POST /v1/layout` | Place catalogue products, or pieces given by size and kind, in the current room. Optional `instructions` invoke Qwen for soft preferences |
| `POST /v1/plan` | Recommend and lay out supplied demo options for a confirmed room, budget and text brief |
| `POST /v1/floorplan` | Recognise rooms, doors, windows and the scale of a plan image with our CNN (§9a). No language model involved |
| `POST /v1/apartment` | Recreate the whole apartment from a plan image: walls, openings and rooms in metres (§9b). No language model involved |
| `POST /v1/arrangements` | Go core. Place pieces around existing ones, optionally with preferences; returns placements, unplaced pieces and missed wishes |
| `POST /v1/checks` | Go core. List what is wrong with given placements |
| `POST /v1/designs` | Go core. Choose products and lay out a whole room within a budget |

### `POST /v1/recommendations`

```json
{
  "query": "Find a beige Scandinavian sofa and a coffee table for my 4 by 5 metre living room. My budget is 300,000 tenge.",
  "room": {"width": 5, "length": 4, "height": 2.7, "doors": [], "windows": []},
  "budget": 600000,
  "style": null,
  "category": null,
  "existing": [{"item_id": "oslo", "x": 2.5, "z": 0.45, "rotation": 0, "width": 2.1, "depth": 0.9,
                "height": 0.82, "price_kzt": 289000, "category": "sofa"}],
  "previous_query": null
}
```

`budget` is the planner's total room budget. `existing` lists every placed piece with its real size and price. `previous_query` carries the original request when the user answers a clarifying question. Doors use `{wall, offset, width}`. Windows add `sill` (metres above the floor) and `clearance`, the depth that must stay free of pieces taller than the sill. Interior walls are optional: `walls` lists `{along: "x" or "z", at, from, to, doors: [{offset, width}]}`, where `at` is the middle of a 0.1 m partition. The solver treats them like any other wall: pieces stand against both faces, keep their doorways free, and a sofa and its table are not split by one. Whole-room designs assume one open floor, so in a room divided by walls the service asks which pieces are needed instead.

Response (shortened from a live run):

```json
{
  "source": "mebel_kz",
  "status": "validated_set",
  "intent": {"language": "en", "room_type": "living room", "width_m": 4.0, "length_m": 5.0, "budget_kzt": 300000,
             "needs": [{"category": "sofa", "quantity": 1, "colors": ["beige"], "materials": [], "style": "scandinavian"},
                       {"category": "coffee_table", "quantity": 1, "colors": [], "materials": [], "style": null}],
             "spatial": [], "existing_furniture": [], "constraints": [], "missing": []},
  "budget_kzt": 300000,
  "remaining_kzt": 300000,
  "question": null,
  "advice": "Place the sofa and coffee table in a balanced layout …",
  "warnings": ["Availability is not listed. Confirm with the seller before buying."],
  "results": [{
    "product": {"id": "mebel_kz:296368", "source": "mebel_kz", "external_id": "296368", "category": "sofa",
                "name": "Диван прямой Кейсес 140 Велюр Бежевый", "price_kzt": 235060,
                "width": 1.55, "depth": 0.78, "height": 0.87, "color": "Бежевый", "url": "https://mebel.kz/product/…", "…": "…"},
    "reasons": ["Color · Бежевый", "Placed together with the other suggested pieces, with no overlaps.",
                "Within the remaining budget.", "Not confirmed by the listing: style"],
    "placement": {"item_id": "mebel_kz:296368", "x": 2.475, "z": 0.39, "rotation": 0, "width": 1.55, "depth": 0.78,
                  "height": 0.87, "relationships": [], "validation": "validated"},
    "reference": {"source": "mebel_kz", "source_id": "296368", "collection": "catalog"}
  }],
  "references": [{"source": "procthor", "source_id": "LivingRoom:sofa:tv_stand", "collection": "spatial",
                  "kind": "aggregated-procedural", "snippet": "living room layouts: 5596 of 10714 procedurally generated ProcTHOR …"}]
}
```

| Field | Meaning |
|-------|---------|
| `status` | `clarify` (read `question`), `empty`, `individual` or `validated_set` |
| `budget_kzt` | Spending cap for this request: an amount it states, else the planner budget |
| `remaining_kzt` | What new pieces may cost: `min(budget_kzt, planner budget − placed furniture)` |
| `question` | One clarifying question in the request's language |
| `advice` | Optional tip from retrieved knowledge, checked for numbers and links |
| `warnings` | Budget caps, unenforced spatial wishes, unknown availability and similar notes, in English like the planner |
| `results[].reasons` | Template text in the request's language, filled with catalogue values |
| `results[].placement` | Validated against the room as sent |

An amount in the request caps that purchase. With a 289,000 ₸ sofa already placed, "журнальный столик до 100 000 тенге" searches tables up to 100,000 ₸, as long as the planner budget allows it.

**Errors:** `422` for invalid input, such as a query without letters, room sizes outside 1–50 m, unknown fields or a fractional budget. `503` with a `detail` message when Qwen, the embedder, the index or the configured catalogue is unavailable. `404` for an unknown product.

**Whole rooms.** A request that names one supported room and no pieces ("a cosy living room", "спальня") is not answered with a question. `ai/designer.py` scores the Mebel.kz snapshot against the request and asks the Go designer (`POST /v1/designs` of `core/cmd/server`) to choose and place the pieces. The answer is rebuilt from indexed products and must pass the core's checks, otherwise the next design is tried. Supported rooms are the living room, bedroom and office. Kitchens, children's rooms, studios, category filters and requested positions still get the question. Requests that name pieces go through `POST /v1/arrangements`.

### `POST /v1/layout`

Request: `{"room": {...}, "existing": [...], "product_ids": ["mebel_kz:296368"], "pieces": [{"id": "a1", "category": "sofa", "width": 2.1, "depth": 0.9, "height": 0.82}]}`. Up to 12 product IDs and 30 pieces, at least one in all, each ID once. Products are looked up in the index; pieces are placed by size and kind and their `id` is echoed back as `item_id`. Response: `status` (`validated_set`, `partial` or `empty`), `placements` (same shape as above), `unplaced`, `warnings` and `references`.

## 9. Frontend integration

| File | Role |
|------|------|
| `app/services/listing.ts` | Validates marketplace products and turns them into planner products. Parametric stand-in model by category, colour swatch from the listed colour name |
| `app/services/ai.ts` | Typed client. Re-validates every product and placement in responses |
| `app/state/useDiscovery.ts` | Requests, cancellation, stale-response protection, clarification follow-ups, retry, health |
| `app/features/AiDiscovery.tsx` | Loading, error, clarification, empty and result states. Reasons, sources, store link, set and single add |
| `app/state/useProject.ts`, `edit.ts` | Product registry with samples and saved listings. `add` with a suggested spot, `addSet`, `fitsAt` |
| `app/services/projects.ts` | Saves real-product snapshots with the project. Old saves still load |
| `app/features/room/generic.ts` | Index of installed generic models, scaling to catalogue size, Simple/ABO preference |
| `app/services/openings.ts`, `app/features/Openings.tsx` | Doors and windows: validation, resize refit, window rule, wall holes, editor |
| `app/services/walls.ts`, `app/state/useWalls.ts`, `app/features/InnerWalls.tsx` | Interior walls: rules, dragging, editor in numbers ([how it works](room-view.md#editing-walls)) |
| `app/state/useCatalog.ts`, `app/features/CatalogDiscovery.tsx` | Catalogue mode: `/v1/catalog` per category, room-fit filter, details and add |

**Modes.** In development the planner starts in **Find furniture → Catalogue**. E5 searches the selected snapshot without Qwen. **AI search** takes natural-language requests, supports clarifications and refinements, and includes other rooms in the remaining budget. The service checks inferred finishes against terms in the request and its follow-up. The store menu lists indexed catalogues. **Demo** uses sample products and keyword search.

**Doors and windows.** Room settings list every door and window: wall, centre (from the left wall, or from the back wall on side walls), width, and for windows sill and height. **+ Door** and **+ Window** add one at the first free place. Each change is checked (0.6–1.6 m doors, 0.4–4 m windows, inside the wall, between floor and ceiling, no overlap) and refused with a message otherwise. Resizing the room keeps openings on their walls. In the 3D view every opening is a real hole with a window or a door in it ([how the room is built](room-view.md)). The floor plan shows windows in the wall line and doors with their swing. The planner's checks and every request to the service use the same door squares and window rule. Saves from before this change get the window the planner always drew, on the left wall.

**Arrange.** With the service configured, **Arrange** sends every piece in the room as `pieces` to `/v1/layout`, including demo samples. The result is applied only if every piece was placed and the planner's own checks pass; otherwise nothing moves and the message names the pieces that do not fit. **Undo** restores the previous positions.

**Stale requests.** Each search aborts the previous one, and only the newest response updates the panel. Changing room size, budget, style or category clears results. Adding or moving pieces keeps them. A suggested spot is used only if it is still free (`fitsAt`); otherwise the piece goes to the nearest free spot and the planner says so. **Add set to room** is disabled once the room changes after the response.

**Real products in the room.** A placed listing keeps its stable ID (for example `mebel_kz:296368`), real dimensions and price. Scene, floor plan, budget and collision checks look products up in the editor's registry, not only in the sample list. Saving writes a snapshot of each listing in use, with its price and `collected_at` date, under the same storage key (`arca.sample-project.v1`). Saves without snapshots load unchanged. A save whose items reference a missing or invalid snapshot is rejected, and the planner starts empty with a message.

**Layout instructions.** Select **Arrange room** to send instructions to Qwen. An empty room starts a furniture search with those preferences. `ai/preferences.py` converts structured preferences into scores for legal candidates. Instructions can describe a wall, the centre, a corner, a window or a relationship between furniture categories. The planner cancels pending layouts when the project changes.

**Floor plan analyzer.** `app/services/floorPlan.ts` detects enclosed rectangular regions and potential door gaps on a downsampled image in the browser. Review one room and supply its real width. For a selected store, the client sends the confirmed geometry, preferences and budget to `/v1/recommendations`. It previews a verified set or the first individual alternative with prices and seller links. For the demo catalogue, `/v1/plan` asks Qwen to pick sample IDs. The service checks prices, solves the layout and verifies it. The client rechecks the result before preview and supports Undo after import.

**Generic 3D models.** `npm run models` ([`frontend/scripts/fetch-models.mjs`](../frontend/scripts/fetch-models.mjs)) downloads 171 models from [Amazon Berkeley Objects](https://amazon-berkeley-objects.s3.amazonaws.com/index.html) (ABO): 130 pieces of furniture in the ten shop categories and 41 pieces of decor. Every original is checked against its size, the MD5 pinned in [`generic-models.json`](../frontend/scripts/generic-models.json) and the S3 ETag, and its bounds against the listed size (within 3 cm + 3%). ABO models share one convention (+Y up, front towards +Z), so no per-model turn is needed.

[`optimize-model.mjs`](../frontend/scripts/optimize-model.mjs) then makes each model small: at most 14,000 triangles, WebP textures of at most 1024 px, and meshopt compression. The size in metres must stay the same to within a few millimetres, or the model is refused. All 171 take 44 MB in `frontend/public/models/`, which Git ignores. The 35 models used before took 93 MB. The originals are about 0.6 GB and are not kept, unless `--cache <dir>` names a folder for them.

**Which model a product gets.** For a store product the planner compares the models of its category by the stretching they would need, by the listed colour and by the style of the room, or else of the product ([`generic.ts`](../frontend/app/features/room/generic.ts)). Measured on all 4,100 products of the catalogue without a chosen style:

| | 35 models, closest size | 130 models, size and colour |
| --- | --- | --- |
| Products whose model is stretched by more than 25% on some side | 52% | 25% |
| Median of the largest stretch | × 1.26 | × 1.16 |
| Colour difference, 0 to 1 | 0.66 | 0.46 |
| Different models used | 34 | 125 |

These models show the kind of piece at its real footprint and height, never the product itself. **View settings** says so and credits "ABO © Amazon.com, CC BY 4.0, simplified and scaled", with links to the source and the licence. The same credit is written into every GLB. **Simple / ABO** switches between generic models and the parametric shapes, which show the listed colour. Loading shows the parametric shape, as does a failed load or a missing `models/index.json`. Footprints, collisions and the floor plan always use catalogue dimensions, so validity never depends on the model.

**Decor.** Lamps, rugs, pictures, mirrors, plants, vases, ottomans and dining sets come from the same dataset and are drawn at their own real size. No connected store sells them, so they are kept apart from products ([`decor.ts`](../frontend/app/services/decor.ts)): they have no price or link, the tray and the selection call them samples, and they are left out of the budget, the estimate, the shop search and the automatic arrangement. A new item goes where such a thing usually is, for example a picture over the sofa. Lamps and vases stand on the furniture under them and move with it. The leaves of the plants are drawn by aula ([`foliage.ts`](../frontend/app/features/room/foliage.ts)), because ABO has pots but no plants.

## 9a. Floor plan recognition (CNN)

**Model.** aula trains its own network, PlanNet ([`ai/training/net.py`](../ai/training/net.py)): a U-Net with a ResNet-34 encoder and three outputs for a 512 × 512 view of the plan.

- **Boundary:** wall, door, window or background for every pixel.
- **Rooms:** outside, closet, bathroom, living room, bedroom, hall, balcony, kitchen or other for every pixel.
- **Scale:** metres per pixel, with its uncertainty.

It replaces DeepFloorplan (VGG16, R3D plans), which could not tell doors from windows and knew nothing about size. The service used to guess the scale from an assumed 0.85 m door, and that was the main reason why rooms came out with wrong sizes. DeepFloorplan stays as a fallback: the service uses `.aula/plan/plan_net.onnx` when it exists, otherwise `.aula/dfp/floorplan.onnx`.

**Training data.**

| Data | Drawings | What it teaches |
|------|----------|-----------------|
| Rendered plans from 20,871 real flats (ResPlan and SpatialLM-Dataset) | 58,382 | Exact labels and exact scale. [`render.py`](../ai/training/render.py) draws each flat in random styles: wall fills, door and window symbols, furniture, names in English or Russian, printed sizes, noise and compression |
| CubiCasa5K | 4,200 | Real drawings with hand-made labels |

ResPlan geometry is normalised, so the listed floor area restores its scale. CubiCasa5K annotations use 1 cm per pixel. A check on 393 plans supports that: the median door of a plan is 63 to 89 cm wide in 90% of them. The first training took one hour on the development laptop's RTX 4070 (8 GB). A second one of about three hours went on from there, with 60% real drawings, half of them shown as a worse scan (`--rough`: faded ink, tinted paper, blur, noise, compression).

**Result on test drawings neither model has seen**, through the same production code and without OCR, so only the drawing itself is measured (PlanNet after the first training):

| Test drawings | Model | Wall IoU | Door and window IoU | Median size error | Within 10% | Within 25% |
|---|---|---|---|---|---|---|
| CubiCasa5K, real (46) | DeepFloorplan | 0.26 | 0.16 | 93% | 5% | 20% |
| | **PlanNet** | **0.75** | **0.69** | **4.9%** | **76%** | **100%** |
| Rendered flats (47) | DeepFloorplan | 0.50 | 0.10 | 38% | 12% | 37% |
| | **PlanNet** | **0.88** | **0.81** | **4.0%** | **89%** | **100%** |

"Size error" is how far every length in the flat is off. DeepFloorplan gave no scale at all for 10 of the 93 drawings, and its size figures leave those out. CubiCasa5K drawings are Finnish; no Kazakhstan plans have been measured.

**What the second training brought**, on 240 test drawings that were measured once, after all choices had been made on validation drawings:

| Test drawings | Training | Wall IoU | Door and window IoU | Median size error | 90% are below | Within 10% | Within 25% |
|---|---|---|---|---|---|---|---|
| CubiCasa5K, real (150) | first | 0.740 | 0.691 | 4.5% | 10.7% | 85.2% | 99.3% |
| | **second** | **0.755** | **0.718** | **4.1%** | **10.3%** | **87.9%** | **100%** |
| Rendered flats (90) | first | 0.880 | 0.808 | 3.9% | 11.1% | 84.4% | 98.9% |
| | **second** | **0.888** | **0.828** | **3.2%** | **10.7%** | **87.8%** | **100%** |

Over all 240 drawings, walls (+0.013) and openings (+0.025) are better beyond doubt: the 95% intervals are 0.010 to 0.016 and 0.019 to 0.031. The mean size error fell by 0.5 points (0.1 to 0.9). The gain within 10% (+2.9 points, −1.3 to +7.1) could still be chance. On 400 real validation drawings the room types are right for 76% of the floor area, against 68% before.

**Tried and left out:** averaging the answers for four mirrored and turned views. On 400 real validation drawings it adds 0.6 to 1.4 points of IoU, but on rendered plans it loses up to 2.3, sizes get no better, and it takes four times as long.

**From labels to rooms.** Everything after the network is deterministic code:

1. **Rooms.** Walls and openings together enclose the rooms. A break in a wall of up to 1 m without a mark is treated as a doorway the network missed. A wider one is an open passage. Areas the network labels as outside are dropped. A region filling less than 92% of its bounding box uses its largest inner rectangle, because the planner's rooms are rectangles.
2. **Openings.** Doors and windows are taken as marked and cut to the thickness of their wall. With DeepFloorplan they are still guessed from breaks in the walls.
3. **Scale.** The first of these cues that works is used. `scale.source` in the response names it.
   - **Printed room sizes (`printed`).** [RapidOCR](https://github.com/RapidAI/RapidOCR) 1.4.4 (Apache-2.0) reads the text, and [`ai/dimensions.py`](../ai/dimensions.py) parses metric and imperial sizes. A size repeated in feet under the metric one is ignored. Rooms with a printed size take it exactly.
   - **Printed room areas (`printed`),** such as "14,2 м²", as is usual on Kazakh and Russian plans. The areas of several rooms must agree on one scale.
   - **Dimension lines (`printed`)** in millimetres along the walls. At least three different numbers must agree.
   - **The printed total floor area (`printed`),** compared with the drawn floor inside the outer walls.
   - **The network's estimate (`learned`).** Confidence is "medium" when the network itself reports low uncertainty, otherwise "low".

   The network's estimate also guards the printed cues: a reading more than 1.4× away from it is treated as misread. The planner always shows the basis and asks the user to check one wall.

**Timing.** About 3 to 6 s per plan once warm on the development laptop's CPU, including OCR. No GPU is needed.

**Licence.** PlanNet was trained on CubiCasa5K (CC BY-NC-SA 4.0) and SpatialLM-Dataset (CC BY-NC 4.0), so its weights are for non-commercial use only. DeepFloorplan's code and weights are GPL-3.0; aula loads the converted weights and copies none of the code. Neither set of weights is in Git.

**API.** `POST /v1/floorplan` takes `{"image": "<base64 or data URL>"}` (PNG, JPEG or WebP, at most 15 MB and 40 megapixels). It returns `model`, `image_width`, `image_height`, `scale` (`metres_per_pixel` or null, `source`, `labels_used`, `doors_used`, `confidence` none/low/medium/high, `basis`) and `rooms`, largest first. Each room gives `type`, a rectangle in image pixels, `rectangular`, `width_m`/`length_m` (null without a scale), `printed` and `openings` (`kind`, `wall`, `centre`, `span`, `guessed`). Invalid images give 422 and a missing CNN gives 503. Without OCR installed, the endpoint still works with the network's own scale. `/v1/health` reports `floorplan_model`. The image is not stored or logged.

**Planner.** The analyzer first runs the in-browser detector, so it works offline. With `VITE_AI_URL` set, it then sends its downscaled preview (at most 1100 px) to `/v1/floorplan`, and the CNN rooms replace the basic ones when they arrive. Picking a room prefills width, length, the main door and the other detected doors and windows; a checkbox leaves those extras out. Preferences are optional: left empty, the brief follows the room type ("Furnish this bedroom."). `/v1/plan` and Apply work as before, with every check repeated in the browser.

**Checked on sample plans** that are in no training set. Overall size of the flat, compared with the size that follows from the printed measurements:

| Plan | Scale from the text on it | PlanNet without reading text (after the first training) | DeepFloorplan without reading text |
|---|---|---|---|
| `flat1` | 8.22 × 7.01 m | 3% too large (0%) | 1.6× too large |
| `example5` | 11.19 × 13.65 m | 14% too large (16%) | 1.75× too large |
| `30939153` | 7.97 × 10.11 m | 28% too large (27%) | 2.7× too large |
| `123` (two storeys) | 9.64 × 9.88 m, from the printed floor areas | 8% too large (12%) | not measured |

The second training did not help on these four: they look different from every drawing it has seen.

On `30939153` two independent cues agree within 3%: the printed room sizes and the printed total floor area. With text, the rooms take their printed sizes. Without it, a plan can still be a quarter off, so the planner asks for one measured wall. A very small or heavily stylised image can fail: one 419 × 600 px colour-coded drawing gave no walls.

**Reproducing the network.** Copy `plan_net.onnx` from a teammate into `.aula/plan/`, or train it (about 8 GB of downloads, an NVIDIA GPU and roughly five hours; the first training alone gives most of the quality after two):

```powershell
uv venv -p 3.12 .aula\train\.venv
uv pip install -p .aula\train\.venv\Scripts\python.exe torch torchvision --index-url https://download.pytorch.org/whl/cu126
uv pip install -p .aula\train\.venv\Scripts\python.exe -r ai\training\requirements.txt
$py = ".aula\train\.venv\Scripts\python.exe"
# Put ResPlan.zip and split.json in .aula\resplan and cubicasa5k.zip in .aula\cubicasa (links in ai\training\plans.py and cubicasa.py)
& $py -m ai.fetch_spatiallm
& $py -m ai.training.prepare --out .aula/train/plans
& $py -m ai.training.cubicasa .aula/cubicasa/cubicasa5k.zip --out .aula/train/cubicasa
& $py -m ai.training.train_plans --minutes 60 --real .aula/train/cubicasa --out .aula/train/plan_net.pt
& $py -m ai.training.train_plans --minutes 180 --real .aula/train/cubicasa --real-share .6 --rough .5 --lr 2.5e-4 --seed 53 --init .aula/train/plan_net.pt --out .aula/train/plan_net2.pt
& $py -m ai.training.export_plans .aula/train/plan_net2.pt .aula/plan/plan_net.onnx
& $py -m ai.training.compare_plans .aula/train/cubicasa --model .aula/plan/plan_net.onnx --limit 150   # the table above; .aula/train/plans for the rendered flats
```

`--memory .78` keeps part of the GPU's memory free for other programs, and `--pause FILE` stops the training while that file exists. The published weights came from three runs of the second command after each other (60, 72 and 48 minutes, the last at `--lr 1.25e-4`), because the laptop was in use.

The placement model of §7 is trained with `ai.training.rooms` and `ai.training.train_layout`; the exact commands are at the top of [`train_layout.py`](../ai/training/train_layout.py). The DeepFloorplan fallback is converted with [`ai/convert_floorplan.py`](../ai/convert_floorplan.py).

## 9b. Whole-apartment reconstruction

The [apartment endpoint](../ai/apartment.py) estimates an axis-aligned flat from the CNN and OCR results. Check the overlay against a measured dimension before relying on it.

1. **Walls.** The wall mask is split into horizontal and vertical pieces by run length, and each connected piece becomes an axis-aligned box. A piece of uneven depth, such as an outer wall with a pillar, becomes several boxes.
2. **Inside and outside.** A pixel is inside when walls lie in at least three of the four directions, so a gap in the outer wall (the entrance or a window) does not let the outside leak into the rooms.
3. **Scale.** The cues and their order are those of §9a. For printed room sizes, every enclosed area holding exactly one printed size votes metres per pixel for each axis. The value most areas agree on within 6% wins, and a room that agrees along both its sides counts four times as much as one matching side, so a size that covers more than its walls (a bedroom including its wardrobe) cannot skew it. If no such area exists, open-plan areas holding several sizes vote, counting only rooms that still fit inside the area at that scale, and only when two rooms agree.
4. **Partitions.** The CNN misses thin partitions such as a wardrobe's sliding doors. They are read from the image at up to 1200 px: a solid line at least 1.2 m long, darker than the floor on both sides, inside the flat away from the outer wall, and ending at walls. Each line is extended through its end caps to the wall behind them. At this resolution a dashed open-plan boundary still breaks into dashes, so it is not taken for a partition. Partitions are added after the scale vote, because a printed size often includes the wardrobe.
5. **Rooms.** Each printed size becomes a rectangle of exactly that size inside its floor area. Walls that reach up to 12 cm into it give way, because the printed size is the measured one. Its position follows fixed rules: it must contain the label, lie at least 94% on floor (75% in open-plan areas), cross no wall, and touch as many walls as possible. Smaller rooms are placed first, which also splits open-plan areas drawn with dashed lines only. A printed size that does not fit is cut down to the largest rectangle the drawn walls leave, noting that the rest is probably a wardrobe or alcove. Unlabelled enclosed areas over 0.6 m become rooms named from text inside them.
6. **Openings.** Doors and windows are those the network marks. The rest of this step applies only to the DeepFloorplan fallback. There, a break of 0.5 to 4 m in a wall line is an opening: from the end of a wall piece to the next wall along its line. Inside the flat it is a door, unless wider than 1.6 m, which makes it an open-plan passage. In the outer wall it is a window when longer than 1.2 m or drawn as glass, otherwise a door. The next wall may also be perpendicular, as where a laundry doorway ends at a side wall. Such a gap counts only inside the flat, 0.6–1.6 m wide, and starting at a free wall end. Two parallel walls ending level with each other 0.6–1.6 m apart, such as a cupboard's side walls, also frame a door. A room named as an entrance or hall turns outer-wall windows within 0.8 m of it into doors. Each room lists the doors and windows on its edges, and `open` spans: edge stretches with floor behind them and no wall, opening or outside.

Small gaps and T junctions are joined along the wall axes while preserving pixels identified as openings. Window glazing is excluded from inferred partitions. Each editable floor rectangle is trimmed against walls, apertures and previously assigned floors. Opening offsets are adjusted with the floor origin. A note flags printed sizes that were reduced.

Images larger than 1100 px on the long side are first reduced to that size. That is what the planner sends and what these steps are tuned for, so a plan gives the same apartment at any resolution. Before this, the full-size 1800 px sample lost its bathroom label to OCR and came out about 2× too large. `scale` and `image` are reported in the input's own pixels. Scale votes from open-plan areas also need the printed rooms to cover 50–115% of the area's floor. A warm request takes about 3 s on the development laptop.

The response gives `width`, `length` and `height` in metres, `walls` and `openings` as rectangles (metres from the top-left of the walls, x right and z down), `rooms` (`id`, `name`, `x`, `z`, `width`, `length`, `printed`, `note`, `doors`, `windows`, `open`), `scale`, `image` (the origin in preview pixels and metres per pixel, to overlay the result) and `warnings`.

**Planner.** The analyzer opens on **Whole apartment** when the service is configured. Correct the overall width using a known measurement, choose a room and click **Open in planner**. The plan and 3D views share one set of partitions and openings. Drag to turn or tilt the camera. Cutaway walls follow the viewing angle. **Low walls**, **Full walls**, **Labels**, and **Room only** give additional control. Change the active room using a label or the room menu. Height applies across the apartment. Each room keeps its furniture.

### Finish estimate

**Estimate** computes a preliminary budget in tenge for prepared surfaces. The quantities come from the current project and the dated unit rates are editable. The defaults were checked on 22 December 2026.

| Item | Basis |
| --- | --- |
| Painting and installation | [Remstroymebel](https://remstroymebel.kz/rascenki/) starting rates in Astana. Walls 1,500 ₸/m², ceilings 2,000 ₸/m², laminate 2,500 ₸/m², plastic skirting 900 ₸/m. |
| Paint | [StroyDK Белоснежка](https://stroydk.kz/tovary/kraski/interernaya-kraska/kraska-interernaya-belosnezhka-15-kg) at 8,850 ₸ per 15 kg tin. Two coats at 140 g/m² each over walls and ceilings. |
| Laminate | [Snabdi](https://snabdi.kz/) Floorpan Indigo LM-024 at 4,465 ₸/m². Add 10% for cutting, then round up to 2.131 m² packs. |

Wall areas exclude doors, windows and open edges. Skirting excludes door widths and open edges. Rooms labelled bathroom, toilet, shower or laundry skip laminate and skirting. Quantities are pooled before rounding. The estimate excludes surface preparation, wet-area finishes, skirting material, underlay, delivery, electrical work and plumbing. Furniture uses saved prices and appears separately. Unrecognised rooms and alcoves can reduce the estimate.

**Checked on sample plans.** On `flat1` (1800 × 1091 px) the Living Room (4.6 × 3.51 m), Kitchen (3.0 × 2.26 m) and Bathroom (3.02 × 1.6 m) take their printed sizes. The wardrobe partition is read from the image, so the Bedroom is 3.86 × 2.76 m of its printed 4.47 × 2.77 m. All five doors and both windows are found. The L-shaped entrance hall keeps only its largest rectangle. Three more plans, one with two storeys, were checked by overlaying the result on the drawing.

## 10. Running locally

Commands run from the repository root unless noted. Python 3.12, Go 1.24+ and Node.js 20+ are assumed.

Once dependencies and model files are installed, `.venv\Scripts\python.exe -m ai.dev` builds and starts the Go core, the local llama.cpp model if available, the AI API and Vite. It seeds missing design, Mebel.kz and LifeDeco.kz collections from the repository without replacing existing snapshots. Use `--check` for a read-only dependency and index check. With a separate provider, start that provider first. The following commands also support running each component independently.

```powershell
# 1. Python environment (once)
python -m venv .venv
.venv\Scripts\pip install -r ai\requirements-dev.txt

# 2. Qwen server (llama.cpp Vulkan). Check first whether one already runs:
curl http://127.0.0.1:8081/v1/models
.aula\llama\llama-server.exe --host 127.0.0.1 --port 8081 -m .aula\qwen.gguf --alias qwen3-4b-instruct-2507 -ngl 99 -c 8192 -np 1 --no-webui

# 3. Go core (second terminal)
cd core
go run ./cmd/server              # http://127.0.0.1:8080

# 4. AI service (third terminal)
$env:AULA_SOURCE = "mebel_kz"    # optional default store
.venv\Scripts\python -m uvicorn ai.api:app --host 127.0.0.1 --port 8001

# 5. Planner (fourth terminal)
cd frontend
npm ci
npm run dev                      # open http://localhost:5173/planner
```

Model and data files are not in Git. The local `.aula/` folder holds `qwen.gguf`, `llama/`, `model.onnx`, `tokenizer.json` and `aula.sqlite`, plus the research files `simmc.json`, `simmc2-devtest.json`, `procthor/` (see below) and `abo/` (listing metadata used to pick the models). Download Qwen3-4B-Instruct-2507 Q4_K_M GGUF and an ONNX export of `intfloat/multilingual-e5-small` with its `tokenizer.json` from their official Hugging Face repositories.

### Building the index

`python -m ai.ingest <source> <path> [--limit N]` imports one source. It prints accepted, missing-field and rejected counts, and replaces only that source.

```powershell
.venv\Scripts\python -m ai.ingest design ai\knowledge.json
.venv\Scripts\python -m ai.fetch_procthor --out .aula\procthor
.venv\Scripts\python -m ai.ingest procthor .aula\procthor --limit 1000
.venv\Scripts\python -m ai.ingest simmc .aula\simmc.json --limit 40
.venv\Scripts\python -m ai.ingest simmc2 .aula\simmc2-devtest.json --limit 40
.venv\Scripts\python -m ai.ingest mebel_kz pipeline\data\mebel_kz.json --limit 10000
.venv\Scripts\python -m ai.ingest lifedeco_kz pipeline\data\lifedeco_kz.csv --limit 10000
.venv\Scripts\python -m ai.ingest market_kz path\to\authorized-export.csv --limit 10000   # when available
```

**ProcTHOR files.** [`ai/fetch_procthor.py`](../ai/fetch_procthor.py) downloads the three house files (about 63 MB, Git LFS) and `asset-database.json` at pinned commits. Each house file is checked against the SHA-256 and size in its LFS pointer, and the asset database against its Git blob hash. Files already present and valid are kept. `SOURCE.json` records commits, hashes and the licence.

A Market.kz export needs `external_id`, `name`, `category` (one of the 10 categories), `price_kzt`, `width_cm`, `depth_cm`, `height_cm`, `url` (on `market.kz`) and `collected_at`. Optional columns are `color`, `material`, `style`, `subcategory`, `description`, `image_url` and `available`.

### Environment variables

| Variable | Default | Meaning |
|----------|---------|---------|
| `AULA_SOURCE` | `mebel_kz` | Default store. Also supports `lifedeco_kz` and an imported `market_kz` snapshot. |
| `AULA_PROVIDER` | `llama` | `llama` (llama.cpp OpenAI API), `ollama` or `gemini` (hosted) |
| `AULA_BASE_URL` | `http://127.0.0.1:8081` | Inference server |
| `AULA_MODEL` | `qwen3-4b-instruct-2507` | Model alias the server must list |
| `AULA_TIMEOUT` | `60` | Seconds per Qwen call (up to 300) |
| `AULA_TOP_K` | `3` | Knowledge documents per collection and results per category |
| `AULA_DATA` | `.aula` | Folder with model files and `aula.sqlite` |
| `AULA_CORS` | localhost:5173 and :4173 | Comma-separated browser origins |
| `AULA_CORE_ADDR` | `127.0.0.1:8080` | Where the Go core listens |
| `AULA_AI_URL` | `http://127.0.0.1:8001` | Where the Go core finds the AI service, or `off` |
| `AULA_SHOP` | `../pipeline/data/mebel_kz.json` | Catalogue behind the `/api` routes, or `demo` |
| `VITE_AI_URL` | unset | Development uses the local proxy to the Go core on port 8080. Set `off` for demo mode. Production builds require an explicit service URL for AI features. |
| `AULA_CORE_URL` | `http://127.0.0.1:8080` | Where the AI service finds the Go core |
| `GEMINI_API_KEY` | unset | Needed only with `AULA_PROVIDER=gemini` |

By default inference runs locally and needs no API key. The service also reads the ignored `.env` in the repository root.

**Hosted model.** `AULA_PROVIDER=gemini` sends the request text, room settings and retrieved knowledge to the Gemini API instead of a local Qwen. The default model is then `gemini-3.8-flash`. Each search makes two or three paid calls.

## 11. Verification

| Suite | Command | Needs | Result |
|-------|---------|-------|--------|
| AI service, isolated | `.venv\Scripts\python -m pytest ai\tests -q` | Nothing large: hashing encoder, scripted provider, fake segmenter and OCR, fixture files | 334 passed |
| AI service, live | `.venv\Scripts\python -m pytest ai\tests -m live` | Qwen server, E5 files, real index with Mebel.kz | 6 passed |
| Go core | `cd core; go vet ./...; go test ./...` | — | 659 passed, counting subtests |
| Frontend | `cd frontend; npm test` | — | 149 passed (3 live tests skipped) |
| Frontend ↔ service, live | `cd frontend; $env:AULA_LIVE_AI_URL="http://127.0.0.1:8080"; npx vitest run app/services/ai.live.test.ts` | Running Go core and AI service | 3 passed |
| Production build | `cd frontend; npm run build` | — | Passes |

The isolated suite covers ingestion and rejection reasons, cm → m conversion, provenance, retrieval filters, Qwen request format and error handling, the digit guard, English, Russian and Kazakh normalization, clarifications, budget caps, unavailable and oversized products, door and window zones, overlap checks, rotation conventions, explanation fallbacks, missing index, model and catalogue, and every endpoint. It also covers the ProcTHOR fetch against a fake server (LFS pointers, blob hashes, keeping valid files, rejecting tampered ones), pair and facing counts on generated houses, the spacing measures and angle check, the window sill rule, and layout by pieces. The layout tests build the Go core and talk to it over HTTP, so they need Go. The frontend suite covers the ABO model index and fitting, door and window validation, resize refit, wall holes, the window rule, old saves, arrangement (all or nothing) and catalogue browsing.

The live tests send the English and Russian example requests through the real model, embeddings and catalogue. They check that every returned product equals its indexed record. The frontend live test adds the returned set through the planner's own checks and saves it.

### Evaluation of the models

Measured on 27 December 2026 with [`ai/evaluation/`](../ai/evaluation). Prompts, rules and weights were changed after looking at training and tuning data only. Test sets 1 and 2 were read with the earlier version, once during the work and once at the end. Only their totals were looked at, and no change was chosen by them. Test set 3 was read once. Square brackets hold 95% intervals from resampling the test requests.

**1. Is a request understood?** `python -m ai.evaluation.parsing test` with 324 requests. A request counts only when every piece, quantity, colour, material, style, the budget and the room size are right and nothing was made up.

| Test requests | Word list | Rules of §4, no model | Qwen alone | Service before | Service now |
|---|---|---|---|---|---|
| SIMMC 1.0 and 2.0: other people's sentences and labels (120) | 82.5% | 92.5% | 76.7% | 79.2% | **92.5%** |
| Composed, English (60) | 66.7% | 100% | 83.3% | 85.0% | **96.7%** |
| Composed, Russian (60) | 55.0% | 100% | 68.3% | 76.7% | **98.3%** |
| Composed, Kazakh (60) | 50.0% | 85.0% | 73.3% | 70.0% | **91.7%** |
| All that name furniture (300) | 67.3% | 94.0% | 75.7% | 78.0% | **94.3%** |
| A need without a piece named, such as "Where can I hang my coats?" (24) | 0% | 0% | 75.0% | 58.3% | **75.0%** |

- **When furniture is named**, the service gained 16.3 points [12.3, 20.7]. The word rules brought this. Without any model they read these requests as well as the whole service (difference 0.3 points [−1.7, +2.3]).
- **When only a need is described**, the rules find nothing and the model does all the work. The changed prompt took it from 14 to 18 right of 24 (+16.7 points [0, +37.5]). That is too few sentences to be sure.

SIMMC is the independent check: people wrote those sentences and labels. An AI assistant wrote the patterns of the composed requests and the sentences about a need, and also the rules and the prompt. Composed requests start from an answer drawn at random, so their labels are right by construction, but both kinds are likely to look better than real messages would. None come from real users of aula, and no native speaker has checked the Kazakh ones.

**2. Do the offers meet the request?** `python -m ai.evaluation.offers test`: 180 pieces from the composed test requests, looked for in the 4,084 Mebel.kz products. The filters are the baselines B1 and B1s of the [evaluation plan](evaluation-plan.md), set without a mistake. The searches get the sentence only.

| System | nDCG@5 | Offers among the first five that meet every wish |
|---|---|---|
| B1: category and price, cheapest first | 0.857 | 57.9% |
| B1s: the same with the planner's style filter | 0.876 | 61.4% |
| AI search before | 0.878 | 62.6% |
| **AI search now** | **0.982** | **74.7%** (at best 77.1%) |
| Catalogue search before, meaning only | 0.247 | 16.8% |
| **Catalogue search now, no model** | **0.986** | **75.0%** |

Before, the AI search was no better than the filter with a style (−0.013 [−0.063, +0.036] per request). Now it is: +0.090 [+0.051, +0.128]. The gain over the filter comes almost only from colours, which the planner has no filter for. The gain over the earlier search comes from requests such as "not white" (0.607 → 1.000), from two pieces in one sentence (0.876 → 0.991) and from styles (0.704 → 0.899).

The catalogue search, which the planner opens with, ignored the price and often the kind of furniture: only 29% of what it showed first was a usable offer. It now reads the words and does as well here as the AI search (difference 0.004 [−0.005, +0.019]). All these requests name furniture. For a need without a piece named, use the AI search.

- An offer counts as met when its listing confirms the wish. The search reads listings with the same word lists, so this shows that requests are met, not that people like the offers. That needs the human grades of §3.4 in the evaluation plan.
- The table takes the store's own sorting for granted, so a drawer unit filed under desks counts as a desk. By their titles, all 65 first offers of the price filter for a desk are consoles or drawer units. For the searches it is 2 of 65, and 28 of 65 without the rule for misfiled listings (§5).
- Where a style is asked for, the filter is right by construction: Mebel.kz names no styles, and both the filter and the measure estimate them from the same words. Both searches reach 40.0% there against 44.4% for the filter (at best 54.4%).

**3. Does the ranking agree with people?** `python -m ai.evaluation.graded test`: 101 furniture searches on Amazon, whose products were graded by people (ESCI, Apache-2.0).

| Order of the products | nDCG@5 | Exact matches among the first five |
|---|---|---|
| Chance | 0.682 | 63.4% |
| Word matching (BM25) | 0.792 | 72.5% |
| E5 | 0.812 | 75.2% |
| E5 with +0.2 per confirmed attribute, as in the service | 0.813 | 75.6% |

The formula is better than chance (+0.131 [+0.092, +0.171]). It is not provably better than word matching (+0.021 [−0.012, +0.056]), and on these searches the bonus changes nothing measurable (+0.001 [−0.008, +0.008]). On the 314 training searches any bonus from 0.05 to 0.3 does the same, and adding word matching to E5 brings at most +0.005, which could be chance. So neither was changed.

**4. Floor plans:** §9a.

To repeat the first two, start Qwen, then run `parsing test --out read.json` and `offers test --read read.json`. The second needs no model. For the third, download two files as described in [`pick_esci.py`](../ai/evaluation/pick_esci.py). SIMMC files go to `.aula/simmc.json` and `.aula/simmc2-devtest.json`.

## 12. Known limitations

- Store prices are snapshots. Check current price and availability with each seller. Market.kz requires an authorized export.
- Only 40 turns from each SIMMC set are indexed. Retrieval quality from the dialogue collection is illustrative.
- The placement model learned from one design platform's rooms, mostly bedrooms and living rooms, not from measured Kazakhstan apartments. It copies designers' habits; it knows no ergonomic standard. Coffee tables (44%) and armchairs (46%) agree with designers least.
- Placement preferences are approximate. The solver enforces bounds, openings and collisions.
- Floor plan recognition is still an estimate. The network learned from rendered flats and Finnish drawings and has not been measured on Kazakhstan plans. Without printed sizes most plans are within 10%, but some are up to 28% off, so measure one wall. Room types are wrong for about a quarter of the floor area on real drawings; a printed room name replaces the guess. Russian and Kazakh room names are not read, because the OCR models cover Latin text and digits. Only rectangular rooms are planned.
- The bounded layout search may miss a valid solution. Recommendations try a limited number of substitute products.
- Spelled-out numbers ("four by five metres") are ignored by the digit guard and planner values are used.
- Mebel.kz lists no styles and rarely materials, so these preferences are often "not confirmed" or only estimated from the title.
- Reading the words of a request rests on word lists. A furniture name or colour missing from them is left to Qwen alone, and a brand such as "Modern Arts" can be taken for a style.
- Colours in listings can disagree with product titles. The listing field is shown as given.
- Real products use generic ABO or parametric stand-in models, never their own. Product-specific models remain open.
- Arrange replaces every position; it does not keep pieces the user placed by hand. Undo is one step.
- Cutaway mode lowers the walls on the viewer's side. A window in one of them shows as a blue strip on the cut. Full walls show the complete frames.
- Apartment reconstruction handles axis-aligned walls only. Rooms come from printed sizes; without them, room rectangles follow the drawn walls and the scale is an estimate. Openings with no wall on one side (a doorway into an open area) are not found. Partitions are found only when drawn as solid, axis-aligned lines. Rooms with an irregular floor are cut down to one rectangle, so part of an L-shaped hall can be left outside every room. Rooms smaller than 1 m are shown but cannot be furnished.
- Warnings are in English. Reasons and questions follow the request's language.
- Rotations are quarter turns. Clearance in front of pieces is a soft score, not a hard rule, as in the prototype solver.

## 13. Next steps for the team

1. **Data:** obtain an authorized Market.kz export and import it. Index more SIMMC turns. Measured apartment layouts from Kazakhstan would show whether the placement model fits local flats.
2. **Core API (Go):** add authentication and store projects in PostgreSQL with listing snapshots; they are in memory now.
3. **Storage:** move `Index` to PostgreSQL and pgvector (`item_embeddings`) using the same four methods.
4. **Floor plans:** collect and annotate Kazakhstan plans, measure the network on them and fine-tune it. Recognise non-rectangular rooms.
5. **Planner:** a "place set" preview, keeping hand-placed pieces fixed during Arrange, Kazakh interface strings.
6. **Model work:** two team members grade offers for real requests (§3.4 of the evaluation plan); this is the only way to show that people prefer them. A native speaker checks the Kazakh texts. Fine-tuning the extraction step has little left to gain on the present test requests, so collect real ones first. Keep deterministic validation regardless.
