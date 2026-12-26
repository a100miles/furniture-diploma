# AI Service: RAG-Enhanced Qwen Recommendations

**Task:** DIP-29 · **Branch:** `DIP-29-aula-qwen-rag` · **Status:** functional vertical slice, December 2026

This document covers the Python AI service in [`ai/`](../ai) and its connection to the MVP planner in [`frontend/app/`](../frontend/app). The service is a **domain-specialized, retrieval-augmented Qwen system**. Qwen3-4B-Instruct-2507 is used as released. It has **not** been fine-tuned, and no language model was trained.

## 1. Status at a glance

| Area | Status | Notes |
|------|--------|-------|
| Qwen intent extraction (EN, RU) | ✅ Implemented, live-tested | Structured JSON through llama.cpp's JSON-schema mode |
| Kazakh requests | 🧪 Experimental | Detected and answered with Kazakh templates. Not systematically tested |
| Multilingual retrieval (E5) | ✅ Implemented, live-tested | `intfloat/multilingual-e5-small`, ONNX Runtime, CPU |
| Persistent vector index | ✅ Implemented | SQLite, exact cosine search, behind an interface for pgvector |
| Catalogue grounding and ranking | ✅ Implemented, live-tested | Only indexed products are returned, unchanged |
| Deterministic fit, budget and layout checks | ✅ Implemented | Reuses `backend/app/geometry.py` and `backend/app/layout.py` |
| Grounded explanations | ✅ Implemented | Qwen selects verified facts. Code writes the text |
| FastAPI endpoints | ✅ Implemented | Health, model health, recommendations, catalogue, product lookup, layout |
| Frontend integration | ✅ Implemented | AI panel, real products in 3D, 2D, editor and saves |
| Doors and windows in the planner | ✅ Implemented | Edited per wall, drawn in 3D and 2D, enforced by the planner and the service (§9) |
| Automatic arrangement | ✅ Implemented | **Arrange** lays out every piece through `/v1/layout`, with optional Qwen instructions and Undo (§9) |
| Catalogue without AI | ✅ Implemented | Browse the marketplace snapshot by semantic search, no Qwen call (§9) |
| Market.kz catalogue | ⛔ Blocked | Adapter ready. No authorized export yet (see §6) |
| Mebel.kz catalogue | Default store | 4,084 products collected on 23 October 2026 |
| LifeDeco.kz catalogue | Selectable store | 16 listings with dimensions and prices collected on 22 December 2026 |
| Placement model | Implemented | Learned on 5,846 pairs from ProcTHOR training houses. See §7. |
| Renovation estimate | Implemented | Editable Astana finishing rates for a room or the whole flat |
| ProcTHOR-10K layouts | ✅ Implemented | 10,000 procedurally generated houses: 104 aggregated pair patterns indexed, two spacing statistics used by the solver (§7) |
| SIMMC Furniture, SIMMC 2.0 | ✅ Partial | 40 turns each indexed |
| 3D-FRONT, 3D-FUTURE, InstructScene | ⛔ Not used | Team decision: replaced by ProcTHOR-10K (layouts) and ABO (3D models). Adapters removed (§6) |
| Generic 3D models in the planner | ✅ Implemented, opt-out | 35 Amazon Berkeley Objects models (CC BY 4.0) for all 10 categories, scaled to catalogue sizes, labelled and credited (§9) |
| Spatial wishes ("next to the window") | ✅ Implemented | Soft preferences during placement |
| Floor plan recognition (CNN + OCR) | 🧪 Experimental | DeepFloorplan segments plan images. Printed room sizes read by OCR set the scale, with doorways or room areas as the fallback. Rooms, doors and windows prefill the analyzer for the user to confirm (§9a) |
| LoRA/QLoRA fine-tuning, model evaluation | 📋 Planned | See §11 |

## 2. Architecture

```
Browser (React planner)
   │  POST /v1/recommendations {query, room, budget, style, category, existing[]}
   ▼
ai/api.py ─── FastAPI adapter (later called by the Go core API)
   │
   ▼
ai/service.py ── orchestration
   ├─ ai/provider.py   Qwen client: intent extraction, reason selection, advice
   ├─ ai/lexicon.py    language detection; colour, material, style normalization (EN/RU/KK)
   ├─ ai/index.py      E5 embeddings + persistent vector index (four collections)
   ├─ ai/ranking.py    hard filters, cosine similarity, verified attribute matches
   └─ ai/geometry.py   placement and validation (reuses backend/app/layout.py and geometry.py)

Offline: ai/ingest.py ← ai/catalog.py (Market.kz / Mebel.kz / LifeDeco.kz snapshots)
                      ← ai/datasets.py (ProcTHOR-10K, SIMMC, SIMMC 2.0)
                      ← ai/knowledge.json (project design guidance)
```

Model inference, retrieval, marketplace import, ranking, geometry and the HTTP API live in separate modules. The service keeps the planned split from [architecture.md](architecture.md): a Python AI service behind the Go core API. Until the Go API exists, the planner calls the AI service directly.

### Request workflow

| Step | Who decides | Module |
|------|-------------|--------|
| 1. Receive the request and the current room, including placed pieces | — | `api.py` |
| 2. Extract intent: room type, dimensions, categories and quantities, budget, colours, materials, style, spatial wishes, existing furniture, constraints, missing information | Qwen proposes | `provider.extract` |
| 3. Fix the language from the script. Drop numbers the user never wrote. Drop implausible dimensions | Code | `provider.extract`, `lexicon.detect_language` |
| 4. Check conflicts with planner settings (room size, height, category filter, style) and missing categories. If any, return one clarifying question | Code | `service.clarification` |
| 5. Retrieve design, spatial and dialogue knowledge, with provenance | Code | `service.retrieve`, `index.search` |
| 6. Rank catalogue products per requested category after hard filters | Code | `ranking.rank` |
| 7. Place pieces, as a set when possible, else individually. Verify every placement | Code | `service.bundle`, `geometry.place`, `geometry.verify` |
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
- The language comes from the script of the request (`lexicon.detect_language`). The earlier build let Qwen classify the language and labelled a Russian request as Kazakh.
- Dimensions and budgets are kept only if the request contains digits, and dimensions only within 1–50 m. An amount written in the request, such as `300,000 tenge` or `550 000 тенге`, is parsed by a regular expression and takes precedence over the model's number.
- Explanations are reason **codes** (`space`, `budget`, `category`, `color`, `material`, `style`). Codes that an offer's facts do not support are dropped. The visible text comes from fixed templates filled with catalogue values.
- The design tip is discarded if it contains digits, links, currency words or more than 240 characters. The interface labels it "based on retrieved examples, not a verified rule".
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

1. Hard filters: the configured source, the requested category, not listed as unavailable, price within the remaining budget, and a footprint and height that fit the empty room in some orientation.
2. Similarity: cosine similarity between the E5 vector of the request and the product text. English requests are expanded with Russian category and attribute words, such as `sofa beige диван бежевый`, because listings are in Russian.
3. Preferences: +0.2 for each colour, material or style that the catalogue confirms. The listing's own field counts first. A word in the listing title counts when the field is empty, and the reason says so ("Material · velour (from the listing title)").
4. Unknown attributes are never treated as matches. Mebel.kz lists no styles, so a requested style appears as "Not confirmed by the listing: style". Such a product is not excluded. Excluding it would have emptied every styled search.

[`ai/lexicon.py`](../ai/lexicon.py) maps English, Russian and Kazakh words to canonical keys, so `beige`, `бежевый`, `бежевого` and the catalogue's `Бежевый` compare equal. A stem matches only with an ordinary ending. For example, `сер*` matches `серый` but not the model name `Серена`, and `мех*` matches `меховой` but not `механизм`.

## 6. Data sources and integration status

No dataset is called integrated unless its records were processed. Counts are records accepted by the ingestion code from local files.

| Source | Access and licence | Processed here | Status |
|--------|-------------------|----------------|--------|
| **Market.kz** | The HTTPS certificate failed hostname verification, so authorized public access could not be confirmed. No scraping was attempted | — | ⛔ Blocked. Adapter for a legitimately obtained JSON, JSONL or CSV export is ready and tested. It stays the configured default (`AULA_SOURCE=market_kz`) |
| **Mebel.kz** | Existing team pipeline (`pipeline/`) | 4,084 products from `pipeline/data/mebel_kz.json` | Default store with the original snapshot |
| **LifeDeco.kz** | [Store](https://lifedeco.kz/) listings linked in each CSV row | 16 products in `pipeline/data/lifedeco_kz.csv` | Limited sample. Stock is unconfirmed. Seller images are linked where available. |
| **ProcTHOR-10K** | Apache-2.0 (`allenai/procthor-10k` and `allenai/procthor`). Houses at commit `4391935`, asset sizes from `asset-database.json` at commit `53d5bd4` | All 10,000 houses, 33,590 rooms (14,446 bedrooms, 10,714 living rooms, 6,435 kitchens, 1,995 bathrooms), none rejected | ✅ Implemented. 104 pair patterns, plus spacing statistics (§7). **Procedurally generated** houses, labelled as such |
| **SIMMC Furniture** (SIMMC 1.0) | `CC-BY-NC-SA-4.0` | 40 turns indexed. The local dev file holds 4,827 usable furniture turns | ✅ Partial. Human-collected (Wizard-of-Oz) dialogues |
| **SIMMC 2.0** | `CC-BY-NC-SA-4.0` | 40 turns indexed. The local devtest file holds 2,060 usable furniture turns | ✅ Partial. Simulated dialogues paraphrased by humans. Fashion dialogues are skipped |
| **Amazon Berkeley Objects (ABO)** | CC BY 4.0, attribution "Amazon.com". Listings and 3D model metadata from the public S3 bucket | 35 GLB models (about 93 MB) picked from the 7,953 objects with 3D models | ✅ Generic 3D models in the planner (§9). Not indexed: ABO products are Amazon's, not Kazakhstan listings |
| **3D-FRONT, 3D-FUTURE, InstructScene** | 3D-FRONT and 3D-FUTURE need an approved application; InstructScene is derived from them | — | ⛔ Not used, by team decision. Replaced by ProcTHOR-10K and ABO. The adapters, fetch script and fixtures were removed; Git history keeps them |

**Licence consequence.** SIMMC and SIMMC 2.0 are non-commercial (CC-BY-NC-SA-4.0). They are suitable for this diploma research. A commercial launch would need to remove them from the index or obtain other permission. ProcTHOR-10K (Apache-2.0) and ABO (CC BY 4.0, with attribution) allow commercial use. The catalogue and project guidance are unaffected.

### Normalized schemas

[`ai/schemas.py`](../ai/schemas.py) defines all records with Pydantic. Unknown fields are rejected.

- **`Product`** (catalogue): `id` = `"{source}:{external_id}"` (stable), `source`, `external_id`, `category` (10 categories), `subcategory`, `name`, `price_kzt` (integer > 0), `width`, `depth`, `height` (metres, 0.1–5), `material`, `color`, `style`, `description`, `url` (HTTPS on the store's own domain), `image_url`, `available`, `collected_at` (with time zone).
- **`Document`** (any collection): `collection`, `source`, `source_id`, `text` (≤ 4,000 characters), `metadata`.
- **`Piece`** (layout only): `id`, `category`, `width`, `depth`, `height`. A piece placed by size and kind, such as a demo sample that no catalogue lists.

### Units

The pipeline stores centimetres; the planner and the AI service use metres. [`ai/catalog.py`](../ai/catalog.py) reuses `pipeline/catalog_pipeline/normalize.py`: `to_cm` for units, and `check` for plausible sizes (10–500 cm) and prices. It then divides by 100, so 201 cm becomes 2.01 m. Rows with a missing or implausible dimension, a missing price or another store's link are rejected and counted by reason. Nothing is estimated.

## 7. Geometry and layout

All placements use the MVP planner's conventions: metres, floor `[0, width] × [0, length]`, item origin at the floor centre of its footprint, and quarter-turn rotations. At 0° the front faces +z. **Positive turns are clockwise seen from above**, so 90° faces −x, matching `frontend/app/features/room/Scene.tsx` and the floor-plan marker.

`backend/app/layout.py` counts turns the other way (90° faces +x). [`ai/geometry.py`](../ai/geometry.py) converts at that boundary with `solver()`. Footprints are the same for 90° and 270°, so validity never depends on the conversion. Without it, a sofa on a side wall would face the wall.

**Placement.** The solver adds exact wall centres, corners and alignment points to the prototype wall and grid candidates. It keeps up to five spatially distinct partial arrangements, or two for sets over ten pieces. Each step favours complete placements, then compares design scores. Soft penalties discourage blocking an approach to a door, an open passage or the working side of a desk or wardrobe. A chair can use its desk's working space. Recommendation sets reserve enough budget for later pieces and try alternative products if the preferred set fails.

**Pair model.** `ai/pair_ranker.py` fits a linear Bradley–Terry model on ProcTHOR training houses. The three relationships cover 4,571 TV stands near sofas, 858 nightstands near beds and 417 chairs near desks. Chairs serve as a proxy for office chairs. The comparison features measure facing direction, lateral and axial offset, and distance. A piece can earn or lose up to 1.5 score points. Hard collision and boundary checks always apply.

Run `python -m ai.pair_ranker .aula/procthor` to reproduce `ai/pair_weights.json`. Add `--evaluate` to score saved weights on the validation split. The observed placement won 2,795 of 3,188 comparisons (87.67%, ties split) against rotations and translations of the same pair. This tests the pair model alone. It does not measure floor plan accuracy, whole-room quality or human preferences. The separate spacing table below uses all splits.

**Validation** (`geometry.verify`) checks every new piece independently of the solver: inside the walls, not taller than the room, clear of door swing squares and window clearance strips, and no overlap with placed or other new pieces.

**Windows.** Each window has a `sill` height (default 0). Only pieces **lower than the sill** may stand in the 0.5 m strip in front of it, so a coffee table or low TV stand can go under a window and a bookcase cannot. The planner applies the same rule.

**Spacing from data.** [`ai/layout_stats.py`](../ai/layout_stats.py) measures four spacings on all ProcTHOR-10K rooms, using each object's size from the asset database and its rotation. [`ai/layout_stats.json`](../ai/layout_stats.json) is committed. It holds aggregates only (counts and quartiles) with both commits and the licence. A measure needs at least 30 pairs; otherwise the prototype's hand-set constant stays:

| Spacing | Pairs | ProcTHOR median (middle half) | Prototype constant | Used |
|---------|-------|-------------------------------|--------------------|------|
| Sofa front to coffee table edge | 7 | 0.59 m (0.55–0.78) | 0.45 m | Constant (too few pairs) |
| Armchair to coffee table, centres | 23 | 2.35 m (1.61–2.63) | 1.2 m | Constant (too few pairs) |
| TV stand to sofa, centres | 5,710 | 2.95 m (2.71–3.12) | 2.8 m | **ProcTHOR** |
| Bed side to nightstand edge, at the bed's head | 443 | 0.18 m (0.09–0.35) | 0.05 m | **ProcTHOR** |

`geometry.prior` adds back the prototype's term and subtracts the same term with the observed target, at the prototype's own weight. Only the constant changes; walkway, facing and door terms keep their balance. A test checks that equal values reproduce the prototype layout exactly. The solver never targets a negative gap, and overlaps stay invalid. The angle convention is checked on the data: with Unity's sign, 71.6% of TV stands face their nearest sofa; the opposite sign is rejected. Without the statistics file the prototype constants are used.

**Relationships** such as "in front of sofa (mebel_kz:296368); distance 3.34 m (ProcTHOR: median 2.95 m, middle half 2.71 to 3.12 m, 5710 pairs)" are computed from coordinates and the statistics file, not generated.

**Set versus individual results:**

- `validated_set`: all pieces were placed together and passed every check, within the remaining budget. The planner offers **Add set to room**.
- `individual`: each piece fits the current room on its own. They are alternatives and were not checked together.

## 8. API contract

Base URL: `http://127.0.0.1:8001` by default. Interactive documentation is served at `/docs`. All bodies are JSON.

| Method and path | Purpose |
|-----------------|---------|
| `GET /v1/health` | Service status, model availability, index counts per source, `ready` flag |
| `GET /v1/health/model` | Qwen availability and check time |
| `POST /v1/recommendations` | Natural-language recommendation (below) |
| `GET /v1/catalog?q=&category=&max_price=&limit=&source=` | Semantic search of one store. The optional `source` also works in the recommendations JSON body. |
| `GET /v1/products/{source}:{external_id}` | Exact product lookup, for example to refresh a saved project |
| `POST /v1/layout` | Place catalogue products, or pieces given by size and kind, in the current room. Optional `instructions` invoke Qwen for soft preferences |
| `POST /v1/plan` | Recommend and lay out supplied demo options for a confirmed room, budget and text brief |
| `POST /v1/floorplan` | Recognise rooms, doors and windows in a plan image with the DeepFloorplan CNN (§9a). No language model involved |
| `POST /v1/apartment` | Recreate the whole apartment from a plan image: walls, openings and rooms in metres (§9b). No language model involved |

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

`budget` is the planner's total room budget. `existing` lists every placed piece with its real size and price. `previous_query` carries the original request when the user answers a clarifying question. Doors use `{wall, offset, width}`. Windows add `sill` (metres above the floor) and `clearance`, the depth that must stay free of pieces taller than the sill.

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

**Whole rooms.** A request that names one supported room and no pieces ("a cosy living room", "спальня") is not answered with a question. `ai/designer.py` scores the Mebel.kz snapshot against the request and asks the Go designer (`POST /v1/designs` of `core/cmd/server`) to choose and place the pieces. The answer is rebuilt from indexed products and must pass `geometry.verify`, otherwise the next design is tried. Supported rooms are the living room, bedroom and office. Kitchens, children's rooms, studios, category filters and requested positions still get the question, and so does every request while the designer is not running. Requests that name pieces use the Python layout.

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
| `app/state/useCatalog.ts`, `app/features/CatalogDiscovery.tsx` | Catalogue mode: `/v1/catalog` per category, room-fit filter, details and add |

**Modes.** In development the planner starts in **Find furniture → Catalogue**. E5 searches the selected snapshot without Qwen. **AI search** takes natural-language requests, supports clarifications and refinements, and includes other rooms in the remaining budget. The service checks inferred finishes against terms in the request and its follow-up. The store menu lists indexed catalogues. **Demo** uses sample products and keyword search.

**Doors and windows.** Room settings list every door and window: wall, centre (from the left wall, or from the back wall on side walls), width, and for windows sill and height. **+ Door** and **+ Window** add one at the first free place. Each change is checked (0.6–1.6 m doors, 0.4–4 m windows, inside the wall, between floor and ceiling, no overlap) and refused with a message otherwise. Resizing the room keeps openings on their walls. The 3D view cuts real holes into the back and left walls and draws a casement window (frame, one or two sashes with handles, a fixed top light on tall windows, glass, sill board) and a door standing open into the room. Openings in the front and right walls, which the camera cuts away, are marked on the floor. The floor plan shows windows in the wall line and doors with their swing. The planner's checks and every request to the service use the same door squares and window rule. Saves from before this change get the window the planner always drew, on the left wall.

**Arrange.** With the service configured, **Arrange** sends every piece in the room as `pieces` to `/v1/layout`, including demo samples. The result is applied only if every piece was placed and the planner's own checks pass; otherwise nothing moves and the message names the pieces that do not fit. **Undo** restores the previous positions until the next edit.

**Stale requests.** Each search aborts the previous one, and only the newest response updates the panel. Changing room size, budget, style or category clears results. Adding or moving pieces keeps them. A suggested spot is used only if it is still free (`fitsAt`); otherwise the piece goes to the nearest free spot and the planner says so. **Add set to room** is disabled once the room changes after the response.

**Real products in the room.** A placed listing keeps its stable ID (for example `mebel_kz:296368`), real dimensions and price. Scene, floor plan, budget and collision checks look products up in the editor's registry, not only in the sample list. Saving writes a snapshot of each listing in use, with its price and `collected_at` date, under the same storage key (`arca.sample-project.v1`). Saves without snapshots load unchanged. A save whose items reference a missing or invalid snapshot is rejected, and the planner starts empty with a message.

**Layout instructions.** Select **Arrange room** to send instructions to Qwen. An empty room starts a furniture search with those preferences. `ai/preferences.py` converts structured preferences into scores for legal candidates. Instructions can describe a wall, the centre, a corner, a window or a relationship between furniture categories. The planner cancels pending layouts when the project changes.

**Floor plan analyzer.** `app/services/floorPlan.ts` detects enclosed rectangular regions and potential door gaps on a downsampled image in the browser. Review one room and supply its real width. For a selected store, the client sends the confirmed geometry, preferences and budget to `/v1/recommendations`. It previews a verified set or the first individual alternative with prices and seller links. For the demo catalogue, `/v1/plan` asks Qwen to pick sample IDs. The service checks prices, solves the layout and verifies it. The client rechecks the result before preview and supports Undo after import.

**Generic 3D models.** `npm run models` ([`frontend/scripts/fetch-models.mjs`](../frontend/scripts/fetch-models.mjs)) downloads 35 GLB models from [Amazon Berkeley Objects](https://amazon-berkeley-objects.s3.amazonaws.com/index.html) (about 93 MB) into `frontend/public/models/`, which Git ignores. Every file is checked against its size, the MD5 pinned in [`generic-models.json`](../frontend/scripts/generic-models.json) and the S3 ETag. The script then reads each model's bounds from the GLB and requires them to match the listed size (within 3 cm + 3%), standing on the floor. ABO models share one convention (+Y up, front towards +Z), so no per-model turn is needed.

The manifest covers sofas, armchairs, office chairs, coffee tables, desks, beds, bookshelves, wardrobes, TV stands and nightstands. Style tags are planner suggestions. The room style takes priority over the product style, and proportions determine the closest match among compatible models. Each model is fitted in its own coordinate system before positioning and rotation.

These models show the kind of piece at its real footprint and height, never the product itself. When a selected piece uses one, the 3D view says "Generic model at the listed size. The real product looks different." and credits "ABO © Amazon.com, CC BY 4.0, scaled", with links to the model's listing and the licence. **Simple / ABO** switches between generic models and the parametric shapes, which show the listed colour. The choice is remembered per browser. Loading shows the parametric shape, as does a failed load or a missing `models/index.json`; a model that fails stops being labelled as generic. Footprints, collisions and the floor plan always use catalogue dimensions, so validity never depends on the model.

## 9a. Floor plan recognition (CNN)

**Model choice.** The team chose DeepFloorplan (Zeng et al., ICCV 2019) through its maintained TensorFlow 2 port [zcemycl/TF2DeepFloorplan](https://github.com/zcemycl/TF2DeepFloorplan) (commit `b5860f2`). It is a VGG16 encoder with two decoders: per-pixel room type (closet, bathroom, living/kitchen/dining, bedroom, hall, balcony) and room boundary (wall, opening, background). The published weights were trained on R3D. CubiCasa5K was the alternative; it separates doors from windows but is CC BY-NC.

**Licence.** The code and weights are GPL-3.0. Neither repository states a licence for R3D. aula does not copy their code: `ai/floorplan.py` has its own pre- and post-processing and only loads the converted weights. Treat the weights as GPL-3.0 when distributing them; they are not in Git.

**Conversion.** TensorFlow is not a service dependency. [`ai/convert_floorplan.py`](../ai/convert_floorplan.py) runs once in a separate Python 3.11 tools environment with TensorFlow 2.15.1 and tf2onnx 1.16.1. It turns the SavedModel (`model.zip`, sha256 `7791f0d4…9590`) into `.aula/dfp/floorplan.onnx` (116 MB, opset 17), which the service runs with ONNX Runtime on CPU. On the sample plan the ONNX and TensorFlow outputs agree on every pixel's class (largest logit difference 3e-5). Inference takes about 2.5–3.5 s per plan on the development laptop's CPU.

**What is learned and what is not.** Only the per-pixel labels come from the CNN. Everything after them is deterministic code:

1. **Rooms.** Walls and openings are smoothed. Doorways are then closed: a break between two collinear wall runs, up to 14% of the image wide, crossing the whole thickness of the thinner wall end. Enclosed free regions that the CNN labels as a room type become rooms. A region filling less than 92% of its bounding box uses its largest inner rectangle, because the planner's rooms are rectangles.
2. **Openings.** The closed doorways are doors. Opening-class pixels are doors when the CNN labels floor on both sides, otherwise windows. The model has one class for doors and windows, so kinds are guesses. Each opening is attached to the room wall it lies on, as a centre and width fraction of that wall. Overlaps are merged, and with a scale, sizes outside the planner's limits are dropped.
3. **Scale.** A CNN cannot know metres. Three cues are tried in order. The response's `scale.source` names the one used.
   - **Printed sizes (`printed`).** [RapidOCR](https://github.com/RapidAI/RapidOCR) 1.4.4 (Apache-2.0; PaddleOCR PP-OCRv4 detection and recognition models in ONNX, shipped in the wheel) reads the text, using 4 threads. [`ai/dimensions.py`](../ai/dimensions.py) parses room-size labels: metric with or without units (`2.8 m X 4.4 m`, `3,2 м × 4,5 м`, `3450 x 2800`, `5.23x3.39m`) and imperial (`13'4" x 9'1"`, `9.8 ft x 11.1 ft`). A bare value counts as millimetres from 500, centimetres from 100, and metres only with a decimal point. OCR often drops the point in `4.0 m`, so a two-digit metre value is also tried divided by ten. A label counts only if it lies inside exactly one rectangular recognised room and one orientation agrees with that room's drawn proportions within 1.3×. With three or more labels, any more than 1.25× from the median scale is dropped. Metric labels win over imperial ones. Such rooms take the printed size directly (`printed: true`); the median scale sizes the others. Confidence is "high" with two or more labels.
   - **Doorways (`doors`).** Otherwise the service takes the median interior doorway as 0.85 m. It cross-checks that against typical room areas (bedroom 12 m², living 18 m², bathroom 4 m²).
   - **Room areas (`typical`).** If doorways and room areas disagree by more than 1.6×, or no doorway is found, the room-area estimate is used and the reason is given. Doorway and room-area confidence is at most "medium". The planner always shows the basis and asks the user to correct the size with one measured wall.

**Timing.** About 4 s per plan once warm on the development laptop's CPU: about 2.5 s for the CNN and 1.5 s for OCR. The first request also loads both models. Running them in parallel saved nothing because they share the CPU.

**API.** `POST /v1/floorplan` takes `{"image": "<base64 or data URL>"}` (PNG, JPEG or WebP, at most 15 MB and 40 megapixels). It returns `model`, `image_width`, `image_height`, `scale` (`metres_per_pixel` or null, `source`, `labels_used`, `doors_used`, `confidence` none/low/medium/high, `basis`) and `rooms`, largest first. Each room gives `type`, a rectangle in image pixels, `rectangular`, `width_m`/`length_m` (null without a scale), `printed` and `openings` (`kind`, `wall`, `centre`, `span`, `guessed`). Invalid images give 422 and a missing CNN gives 503. Without OCR installed, the endpoint still works using doorways and room areas. `/v1/health` reports `floorplan_model`. The image is not stored or logged.

**Planner.** The analyzer first runs the in-browser detector, so it works offline. With `VITE_AI_URL` set, it then sends its downscaled preview (at most 1100 px) to `/v1/floorplan`, and the CNN rooms replace the basic ones when they arrive. Picking a room prefills width, length, the main door and the other detected doors and windows; a checkbox leaves those extras out. Preferences are optional: left empty, the brief follows the room type ("Furnish this bedroom."). `/v1/plan` and Apply work as before, with every check repeated in the browser.

**Checked on the repository's sample plans.** On a UK flat, OCR read three printed sizes, including `40mX44m` restored to 4.0 × 4.4 m. Reception, Bedroom 1 and Kitchen took them exactly. The L-shaped Bedroom 2 is sized by the scale: 2.46 × 3.13 m against 3.0 × 3.4 printed, because only its inner rectangle is used. Without OCR the same plan was about 15% off. On a second plan two labels set the scale, and an unlabelled room came out at 5.22 × 3.41 m against `5.23x3.39m` printed elsewhere on the drawing. A third plan prints no sizes and falls back to doorways. The CNN labelled that reception as a bedroom. On a second plan some rooms merged through wide openings and were not offered. These are spot checks, not an evaluation.

**Setup.**

```powershell
uv venv -p 3.11 .aula\dfp\tools
uv pip install -p .aula\dfp\tools\Scripts\python.exe tensorflow-cpu==2.15.1 tf2onnx==1.16.1 "numpy<2" "onnx<1.17" gdown
.aula\dfp\tools\Scripts\gdown "https://drive.google.com/uc?id=1tuqUPbiZnuubPFHMQqCo1_kFNKq4hU8i" -O .aula\dfp\weights\model.zip
Expand-Archive .aula\dfp\weights\model.zip .aula\dfp\weights
.aula\dfp\tools\Scripts\python.exe ai\convert_floorplan.py   # writes .aula\dfp\floorplan.onnx
```

## 9b. Whole-apartment reconstruction

The [apartment endpoint](../ai/apartment.py) estimates an axis-aligned flat from the CNN and OCR results. Check the overlay against a measured dimension before relying on it.

1. **Walls.** Wall pixels that are light in the image become openings when most walls are drawn dark: the CNN also paints door thresholds and window glass as wall. The wall mask is split into horizontal and vertical pieces by run length, and each connected piece becomes an axis-aligned box.
2. **Inside and outside.** A pixel is inside when walls lie in at least three of the four directions, so a gap in the outer wall (the entrance or a window) does not let the outside leak into the rooms.
3. **Scale.** Every enclosed area holding exactly one printed size votes metres per pixel for each axis. The value most areas agree on within 6% wins, so a size that covers more than its walls (a bedroom including its wardrobe) cannot skew it. If no such area exists, open-plan areas holding several sizes vote, counting only rooms that still fit inside the area at that scale, and only when two rooms agree. Otherwise doorways and typical room areas are used (§9a).
4. **Partitions.** The CNN misses thin partitions such as a wardrobe's sliding doors. They are read from the image at up to 1200 px: a solid line at least 1.2 m long, darker than the floor on both sides, inside the flat away from the outer wall, and ending at walls. Each line is extended through its end caps to the wall behind them. At this resolution a dashed open-plan boundary still breaks into dashes, so it is not taken for a partition. Partitions are added after the scale vote, because a printed size often includes the wardrobe.
5. **Rooms.** Each printed size becomes a rectangle of exactly that size inside its floor area: it must contain the label, lie at least 94% on floor (75% in open-plan areas), cross no wall, and touch as many walls as possible. Smaller rooms are placed first, which also splits open-plan areas drawn with dashed lines only. A printed size that does not fit is cut down to the largest rectangle the drawn walls leave, noting that the rest is probably a wardrobe or alcove. Unlabelled enclosed areas over 0.6 m become rooms named from text inside them.
6. **Openings.** A break of 0.5 to 4 m in a wall line is an opening: from the end of a wall piece to the next wall along its line. Inside the flat it is a door, unless wider than 1.6 m, which makes it an open-plan passage. In the outer wall it is a window when longer than 1.2 m or drawn as glass, otherwise a door. The next wall may also be perpendicular, as where a laundry doorway ends at a side wall. Such a gap counts only inside the flat, 0.6–1.6 m wide, and starting at a free wall end. Two parallel walls ending level with each other 0.6–1.6 m apart, such as a cupboard's side walls, also frame a door. A room named as an entrance or hall turns outer-wall windows within 0.8 m of it into doors. Each room lists the doors and windows on its edges, and `open` spans: edge stretches with floor behind them and no wall, opening or outside.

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

**Checked on one sample plan** (`flat1`, imperial sizes, 1800 × 1091 px). The flat is 8.09 × 6.89 m. Living Room (4.6 × 3.51 m), Kitchen (3.0 × 2.26 m) and Bathroom (3.02 × 1.6 m) came out at their printed sizes in the right places. The scale agrees within 1.5% with one measured off the living room's drawn width. The wardrobe partition was read from the image, so the Bedroom is 3.93 × 2.76 m of its printed 4.47 × 2.77 m. The printed Entrance size includes the Laundry and the hall cupboard, so the Entrance is cut down to 1.68 × 2.1 m between them, and the Laundry is a 0.84 × 1.05 m room of its own. All five doors were found (entrance, bathroom, bedroom, laundry, hall cupboard), and so were both windows. This is one plan, not an evaluation.

## 10. Running locally

Commands run from the repository root unless noted. Python 3.12 and Node.js 20+ are assumed.

Once dependencies and model files are installed, `.venv\Scripts\python.exe -m ai.dev` starts the local llama.cpp model if available, the AI API and Vite. It seeds missing design, Mebel.kz and LifeDeco.kz collections from the repository without replacing existing snapshots. Use `--check` for a read-only dependency and index check. With a separate provider, start that provider first. The following commands also support running each component independently.

```powershell
# 1. Python environment (once)
python -m venv .venv
.venv\Scripts\pip install -r ai\requirements-dev.txt

# 2. Qwen server (llama.cpp Vulkan). Check first whether one already runs:
curl http://127.0.0.1:8081/v1/models
.aula\llama\llama-server.exe --host 127.0.0.1 --port 8081 -m .aula\qwen.gguf --alias qwen3-4b-instruct-2507 -ngl 99 -c 8192 -np 1 --no-webui

# 3. AI service (second terminal)
$env:AULA_SOURCE = "mebel_kz"    # optional default store
.venv\Scripts\python -m uvicorn ai.api:app --host 127.0.0.1 --port 8001

# 4. Planner (third terminal)
cd frontend
npm ci
$env:VITE_AI_URL = "http://127.0.0.1:8001"
npm run dev                      # open http://localhost:5173/planner
```

Model and data files are not in Git. The local `.aula/` folder holds `qwen.gguf`, `llama/`, `model.onnx`, `tokenizer.json` and `aula.sqlite`, plus the research files `simmc.json`, `simmc2-devtest.json`, `procthor/` (see below) and `abo/` (listing metadata used to pick the models). Download Qwen3-4B-Instruct-2507 Q4_K_M GGUF and an ONNX export of `intfloat/multilingual-e5-small` with its `tokenizer.json` from their official Hugging Face repositories.

### Building the index

`python -m ai.ingest <source> <path> [--limit N]` imports one source. It prints accepted, missing-field and rejected counts, and replaces only that source.

```powershell
.venv\Scripts\python -m ai.ingest design ai\knowledge.json
.venv\Scripts\python -m ai.fetch_procthor --out .aula\procthor
.venv\Scripts\python -m ai.ingest procthor .aula\procthor --limit 1000
.venv\Scripts\python -m ai.layout_stats .aula\procthor          # rewrites ai\layout_stats.json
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
| `VITE_AI_URL` | unset | Development uses the local proxy on port 8001. Set `off` for demo mode. Production builds require an explicit service URL for AI features. |
| `AULA_CORE_URL` | `http://127.0.0.1:8080` | Go room designer (`core/cmd/server`) |
| `GEMINI_API_KEY` | unset | Needed only with `AULA_PROVIDER=gemini` |

By default inference runs locally and needs no API key. The service also reads the ignored `.env` in the repository root.

**Hosted model.** `AULA_PROVIDER=gemini` sends the request text, room settings and retrieved knowledge to the Gemini API instead of a local Qwen. The default model is then `gemini-3.8-flash`. Each search makes two or three paid calls.

## 11. Verification

| Suite | Command | Needs | Result |
|-------|---------|-------|--------|
| AI service, isolated | `.venv\Scripts\python -m pytest ai\tests -q` | Nothing large: hashing encoder, scripted provider, fake segmenter and OCR, fixture files | 180 passed |
| AI service, live | `.venv\Scripts\python -m pytest ai\tests -m live` | Qwen server, E5 files, real index with Mebel.kz | 4 passed |
| Frontend | `cd frontend; npm test` | — | 77 passed (3 live tests skipped) |
| Frontend ↔ service, live | `cd frontend; $env:AULA_LIVE_AI_URL="http://127.0.0.1:8001"; npx vitest run app/services/ai.live.test.ts` | Running AI service | 3 passed |
| Production build | `cd frontend; npm run build` | — | Passes |

The isolated suite covers ingestion and rejection reasons, cm → m conversion, provenance, retrieval filters, Qwen request format and error handling, the digit guard, English, Russian and Kazakh normalization, clarifications, budget caps, unavailable and oversized products, door and window zones, overlap checks, rotation conventions, explanation fallbacks, missing index, model and catalogue, and every endpoint. It also covers the ProcTHOR fetch against a fake server (LFS pointers, blob hashes, keeping valid files, rejecting tampered ones), pair and facing counts on generated houses, the spacing measures and angle check, the statistics loader, the solver prior, the window sill rule, and layout by pieces. The frontend suite covers the ABO model index and fitting, door and window validation, resize refit, wall holes, the window rule, old saves, arrangement (all or nothing) and catalogue browsing. Isolated tests use the prototype constants unless a test passes statistics.

The live tests send the English and Russian example requests through the real model, embeddings and catalogue. They check that every returned product equals its indexed record. The frontend live test adds the returned set through the planner's own checks and saves it.

No formal model evaluation was carried out, as agreed for this stage: no nDCG, precision, recall or MRR is reported.

## 12. Known limitations

- Store prices are snapshots. Check current price and availability with each seller. Market.kz requires an authorized export.
- Only 40 turns from each SIMMC set are indexed. Retrieval quality from the dialogue collection is illustrative.
- ProcTHOR houses are procedurally generated, not designed or measured Kazakhstan apartments. The medians replace hand-set constants; they are not ergonomic standards. Coffee tables and armchairs are too rare in them, so those spacings keep the prototype constants.
- Placement preferences are approximate. The solver enforces bounds, openings and collisions.
- Floor plan recognition is experimental. The weights were trained on R3D plans, not Kazakhstan floor plans, and were not fine-tuned. Room types can be wrong, rooms joined by wide openings can merge, door and window kinds are guessed, and without printed sizes the scale is an estimate that the user must confirm. OCR reads only room-size labels inside rooms, not dimension chains along walls. The OCR models are tuned for Chinese and English: Cyrillic units are matched through their Latin look-alikes, and Russian or Kazakh room names are not read. Only rectangular rooms are planned.
- The bounded layout search may miss a valid solution. Recommendations try a limited number of substitute products.
- Spelled-out numbers ("four by five metres") are ignored by the digit guard and planner values are used.
- Mebel.kz lists no styles and rarely materials, so these preferences are often "not confirmed".
- Colours in listings can disagree with product titles. The listing field is shown as given.
- Real products use generic ABO or parametric stand-in models, never their own. Product-specific models remain open.
- Arrange replaces every position; it does not keep pieces the user placed by hand. Undo is one step.
- Cutaway mode draws hidden openings as floor markers. Full walls show the complete frames.
- Apartment reconstruction handles axis-aligned walls only. Rooms come from printed sizes; without them, room rectangles follow the drawn walls and the scale is an estimate. Openings with no wall on one side (a doorway into an open area) are not found. Partitions are found only when drawn as solid, axis-aligned lines. Rooms with an irregular floor are cut down to one rectangle, so part of an L-shaped hall can be left outside every room. Rooms smaller than 1 m are shown but cannot be furnished.
- Warnings are in English. Reasons and questions follow the request's language.
- Rotations are quarter turns. Clearance in front of pieces is a soft score, not a hard rule, as in the prototype solver.

## 13. Next steps for the team

1. **Data:** obtain an authorized Market.kz export and import it. Index more SIMMC turns. Measured apartment layouts from Kazakhstan would be a better spacing source than procedural houses.
2. **Core API (Go):** proxy `/v1/recommendations`, `/v1/catalog` and `/v1/layout`, add authentication, and store projects server-side with listing snapshots. Port `geometry.verify` to the Go layout module, which becomes authoritative.
3. **Storage:** move `Index` to PostgreSQL and pgvector (`item_embeddings`) using the same four methods.
4. **Floor plans:** collect and annotate Kazakhstan plans, then fine-tune the segmenter or train a CubiCasa5K-style model with separate door and window classes. Read dimension chains along walls as another OCR scale cue.
5. **Planner:** a "place set" preview, keeping hand-placed pieces fixed during Arrange, Kazakh interface strings.
6. **Model work:** build an evaluation set from SIMMC and team-written requests, then compare retrieval and extraction quality. Consider LoRA/QLoRA fine-tuning of the extraction step only after that baseline exists. Keep deterministic validation regardless.
