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
| Market.kz catalogue | ⛔ Blocked | Adapter ready. No authorized export yet (see §6) |
| Mebel.kz catalogue | ✅ Development source, opt-in | `AULA_SOURCE=mebel_kz`, 4,084 products |
| InstructScene | ✅ Implemented | 5,754 scenes: 131 aggregated pair patterns indexed, spacing statistics used by the solver (§7) |
| SIMMC Furniture, SIMMC 2.0 | ✅ Partial | 40 turns each indexed |
| 3D-FRONT, 3D-FUTURE | ⛔ Blocked | Adapters written and tested on shaped fixtures only. Needs authorized access |
| Generic 3D models in the planner | ✅ Implemented, opt-out | Six Poly Haven CC0 models scaled to catalogue sizes, parametric fallback, labelled (§9) |
| Spatial wishes ("next to the window") | 📋 Planned | Extracted and shown, not enforced |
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

Offline: ai/ingest.py ← ai/catalog.py (Market.kz / Mebel.kz snapshots)
                      ← ai/datasets.py (InstructScene, SIMMC, SIMMC 2.0, 3D-FRONT, 3D-FUTURE)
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
| `spatial` | Spatial relationships and layout patterns | 131 InstructScene pair patterns from 5,754 scenes |
| `dialogue` | Furniture shopping dialogues | 40 SIMMC turns, 40 SIMMC 2.0 turns |
| `catalog` | Kazakhstan furniture catalogue | 4,084 Mebel.kz products |

Each document keeps `source`, `source_id` and a `kind`: `project-guidance`, `aggregated-derived`, `derived-template`, `observed`, `human-wizard-of-oz` or `simulated-human-paraphrased`. Responses return these references. The planner lists them under "Retrieved knowledge".

**InstructScene patterns.** `ai.ingest instruct <corpus>` counts, for each room type, how many scenes record a relation between two furniture categories (InstructScene labels mapped to planner categories, for example `multi_seat_sofa` and `loveseat_sofa` to `sofa`). A pair is counted once per scene and kept when it occurs in at least 10 scenes, for example "living room layouts: 683 of 813 InstructScene living rooms record a spatial relation between a coffee table and a sofa." The text deliberately leaves out InstructScene's predicates. They are taken in the scene's fixed axes, not from the furniture's facing: a coffee table is "left of" a sofa about as often as "in front of" it. "Closely" does not track distance either: beds and nightstands that touch are rarely "close". Predicate counts stay in the metadata for research. Pointing `ai.ingest` at a single scene folder still indexes that scene's relations one by one (`derived-template`), as before.

Retrieved arrangements are **examples**, not ergonomic rules. A pattern that contains a sofa and a coffee table adds a note to a placement ("pair found in 683 of 813 InstructScene living room scenes"). It never makes a placement valid.

### Index

[`ai/index.py`](../ai/index.py) stores documents in one SQLite table: `docs(source, source_id, collection, text, metadata, vector, encoder)`, keyed by `(source, source_id)`. Search is exact cosine similarity over the filtered rows (collection, source, category). For 4,084 products that takes milliseconds, so an approximate index is unnecessary.

Each import replaces one source in a single transaction. A failed or empty import leaves the previous snapshot in place. The `Index` class exposes `replace`, `counts`, `get` and `search`. A pgvector implementation of those four methods can replace it later without changing the service ([database-schema.md](database-schema.md) already plans `item_embeddings`).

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
| **Mebel.kz** | Existing team pipeline (`pipeline/`), robots.txt-aware | 4,084 of 4,084 products from `pipeline/data/mebel_kz.json` | ✅ Development and verification source. Opt in with `AULA_SOURCE=mebel_kz`. Original data untouched |
| **InstructScene** | Dataset card: `cc-by-nc-sa-4.0`. Derived from 3D-FRONT and 3D-FUTURE, whose terms also apply. Code: MIT | All 5,754 bedroom, living-room and dining-room scenes (layout files only, revision `c8cf0bd`) | ✅ Implemented. 131 pair patterns counted over real scene records, plus four spacing statistics (§7). Directional predicates are kept out of the text (§5). The older single-scene mode words relations from a **template** |
| **SIMMC Furniture** (SIMMC 1.0) | `CC-BY-NC-SA-4.0` | 40 turns indexed. The local dev file holds 4,827 usable furniture turns | ✅ Partial. Human-collected (Wizard-of-Oz) dialogues |
| **SIMMC 2.0** | `CC-BY-NC-SA-4.0` | 40 turns indexed. The local devtest file holds 2,060 usable furniture turns | ✅ Partial. Simulated dialogues paraphrased by humans. Fashion dialogues are skipped |
| **3D-FRONT** | Requires an approved application. Terms could not be re-verified in this iteration (the official terms page returned 404). Earlier project notes record a research licence that restricts commercial use | Shaped test fixture only | ⛔ Blocked. `front_rooms` and `front` adapters still need validation against real authorized records |
| **3D-FUTURE** | As 3D-FRONT | Test rows only | ⛔ Blocked. `future` adapter and the `AssetMapping` interface are ready for the 3D team |

**Licence consequence.** SIMMC, SIMMC 2.0 and InstructScene are non-commercial (CC-BY-NC-SA-4.0). They are suitable for this diploma research. A commercial launch would need to remove them from the index or obtain other permission. The catalogue and project guidance are unaffected.

### Normalized schemas

[`ai/schemas.py`](../ai/schemas.py) defines all records with Pydantic. Unknown fields are rejected.

- **`Product`** (catalogue): `id` = `"{source}:{external_id}"` (stable), `source`, `external_id`, `category` (10 categories), `subcategory`, `name`, `price_kzt` (integer > 0), `width`, `depth`, `height` (metres, 0.1–5), `material`, `color`, `style`, `description`, `url` (HTTPS on the store's own domain), `image_url`, `available`, `collected_at` (with time zone).
- **`Document`** (any collection): `collection`, `source`, `source_id`, `text` (≤ 4,000 characters), `metadata`.
- **`AssetMapping`** (for the 3D team): a reviewed link from a 3D-FUTURE `model_id` to a catalogue `product_id`, with measured size and licence reference. A similar category alone never establishes a match.

### Units

The pipeline stores centimetres; the planner and the AI service use metres. [`ai/catalog.py`](../ai/catalog.py) reuses `pipeline/catalog_pipeline/normalize.py`: `to_cm` for units, and `check` for plausible sizes (10–500 cm) and prices. It then divides by 100, so 201 cm becomes 2.01 m. Rows with a missing or implausible dimension, a missing price or another store's link are rejected and counted by reason. Nothing is estimated.

## 7. Geometry and layout

All placements use the MVP planner's conventions: metres, floor `[0, width] × [0, length]`, item origin at the floor centre of its footprint, and quarter-turn rotations. At 0° the front faces +z. **Positive turns are clockwise seen from above**, so 90° faces −x, matching `frontend/app/features/room/Scene.tsx` and the floor-plan marker.

`backend/app/layout.py` counts turns the other way (90° faces +x). [`ai/geometry.py`](../ai/geometry.py) converts at that boundary with `solver()`. Footprints are the same for 90° and 270°, so validity never depends on the conversion. Without it, a sofa on a side wall would face the wall.

**Placement** reuses the prototype solver: `wall_candidates` for wall pieces (sofa, bed, wardrobe, bookshelf, TV stand, desk, nightstand), a free grid for others, and its `score` function, for example a coffee table in front of the sofa or an armchair facing the table. Pieces already in the planner are fixed anchors and obstacles. Sets are placed in the solver's order: anchors such as the bed or sofa come first.

**Validation** (`geometry.verify`) checks every new piece independently of the solver: inside the walls, not taller than the room, clear of door swing squares and window clearance strips, and no overlap with placed or other new pieces.

**Spacing from data.** [`ai/layout_stats.py`](../ai/layout_stats.py) measures four spacings on all 5,754 InstructScene scenes, using each object's box and facing. [`ai/layout_stats.json`](../ai/layout_stats.json) is committed. It holds aggregates only (counts and quartiles) with the dataset revision and licence. The solver uses these values in place of the prototype's hand-set constants:

| Spacing | Pairs | InstructScene median (middle half) | Prototype constant |
|---------|-------|------------------------------------|--------------------|
| Sofa front to coffee table edge | 1,143 | 0.34 m (0.17–0.49) | 0.45 m |
| Armchair to coffee table, centres | 1,072 | 1.50 m (1.34–1.68) | 1.2 m |
| TV stand to sofa, centres | 973 | 2.80 m (2.50–3.12) | 2.8 m |
| Bed side to nightstand edge | 4,975 | −0.01 m (−0.10–0.07), used as 0 | 0.05 m |

`geometry.prior` adds back the prototype's term and subtracts the same term with the observed target, at the prototype's own weight. Only the constant changes; walkway, facing and door terms keep their balance. A test checks that equal values reproduce the prototype layout exactly. Gaps can be slightly negative because 3D-FRONT boxes include headboards and armrests wider than the frame. The solver never targets a negative gap, and overlaps stay invalid. The angle convention is checked on the data: with it, 98.2% of sofa → nearest coffee table pairs have the table in front. Without the statistics file, or with fewer than 30 pairs for a measure, the prototype constant is used.

**Relationships** such as "in front of sofa (mebel_kz:296368); edge gap 0.32 m (InstructScene: median 0.34 m, middle half 0.17 to 0.49 m, 1143 pairs)" are computed from coordinates and the statistics file, not generated.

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
| `GET /v1/catalog?q=&category=&max_price=&limit=` | Semantic catalogue search in the configured source |
| `GET /v1/products/{source}:{external_id}` | Exact product lookup, for example to refresh a saved project |
| `POST /v1/layout` | Place chosen catalogue products in the current room. No language model involved |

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

`budget` is the planner's total room budget. `existing` lists every placed piece with its real size and price. `previous_query` carries the original request when the user answers a clarifying question. Doors use `{wall, offset, width}`. Windows add `clearance`, the depth that must stay free.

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
  "references": [{"source": "instruct", "source_id": "livingroom:coffee_table:sofa", "collection": "spatial",
                  "kind": "aggregated-derived", "snippet": "living room layouts: 683 of 813 InstructScene …"}]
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

### `POST /v1/layout`

Request: `{"room": {...}, "existing": [...], "product_ids": ["mebel_kz:296368", "mebel_kz:117399"]}` (1–12 IDs). Response: `status` (`validated_set`, `partial` or `empty`), `placements` (same shape as above), `unplaced`, `warnings` and `references`.

## 9. Frontend integration

| File | Role |
|------|------|
| `app/services/listing.ts` | Validates marketplace products and turns them into planner products. Parametric stand-in model by category, colour swatch from the listed colour name |
| `app/services/ai.ts` | Typed client. Re-validates every product and placement in responses |
| `app/state/useDiscovery.ts` | Requests, cancellation, stale-response protection, clarification follow-ups, retry, health |
| `app/features/AiDiscovery.tsx` | Loading, error, clarification, empty and result states. Reasons, sources, store link, set and single add |
| `app/state/useProject.ts`, `edit.ts` | Product registry with samples and saved listings. `add` with a suggested spot, `addSet`, `fitsAt` |
| `app/services/projects.ts` | Saves real-product snapshots with the project. Old saves still load |
| `app/features/room/generic.ts` | Index of installed generic models, scaling to catalogue size, Simple/Detailed preference |

**Modes.** With `VITE_AI_URL` set, the planner starts in AI search and can switch to the demo catalogue. Without it, the planner runs on the 12 sample products and keyword search, labelled as before. AI and sample results are never mixed.

**Stale requests.** Each search aborts the previous one, and only the newest response updates the panel. Changing room size, budget, style or category clears results. Adding or moving pieces keeps them. A suggested spot is used only if it is still free (`fitsAt`); otherwise the piece goes to the nearest free spot and the planner says so. **Add set to room** is disabled once the room changes after the response.

**Real products in the room.** A placed listing keeps its stable ID (for example `mebel_kz:296368`), real dimensions and price. Scene, floor plan, budget and collision checks look products up in the editor's registry, not only in the sample list. Saving writes a snapshot of each listing in use, with its price and `collected_at` date, under the same storage key (`arca.sample-project.v1`). Saves without snapshots load unchanged. A save whose items reference a missing or invalid snapshot is rejected, and the planner starts empty with a message.

Real products are drawn with the existing parametric models, sized from listed dimensions. The details view says so and links to the store listing.

**Generic 3D models.** `npm run models` ([`frontend/scripts/fetch-models.mjs`](../frontend/scripts/fetch-models.mjs)) downloads six CC0 models from Poly Haven (1k glTF, about 9 MB) into `frontend/public/models/`, which Git ignores. It checks every file against the size and MD5 that Poly Haven's API publishes, and checks each model's axes against its listed dimensions. The 3D view then draws, per category, a generic model stretched to each product's own width, height and depth:

| Category | Poly Haven model | Turn |
|----------|------------------|------|
| armchair | `modern_arm_chair_01` | 0 |
| coffee table | `modern_coffee_table_01` | 90° |
| bookshelf | `wooden_display_shelves_01` | 90° |
| TV stand | `modern_wooden_cabinet` | 0 |
| nightstand | `side_table_01` | 0 |
| desk | `metal_office_desk` | 0 |

Sofas, beds, wardrobes and office chairs keep the parametric shapes. Poly Haven's sofas and beds are Victorian or gothic pieces, and it has no office chair or closed wardrobe, so a generic model would misrepresent a modern catalogue piece. Front directions were checked from side projections: the armchair's backrest, the desk's drawer handles and the cabinet's doors. The coffee table, side table and display shelves are symmetric front to back.

These models show the kind of piece at its real footprint and height, never the product itself. When a selected piece uses one, the 3D view says "Generic model at the listed size. The real product looks different." It credits Poly Haven (CC0, attribution not required but given). **Simple / Detailed** switches between generic models and the parametric shapes, which show the listed colour. The choice is remembered per browser. Loading shows the parametric shape, as does a failed load or a missing `models/index.json`; a model that fails stops being labelled as generic. Footprints, collisions and the floor plan always use catalogue dimensions, so validity never depends on the model.

## 10. Running locally

Commands run from the repository root unless noted. Python 3.12 and Node.js 20+ are assumed.

```powershell
# 1. Python environment (once)
python -m venv .venv
.venv\Scripts\pip install -r ai\requirements-dev.txt

# 2. Qwen server (llama.cpp Vulkan). Check first whether one already runs:
curl http://127.0.0.1:8081/v1/models
.aula\llama\llama-server.exe --host 127.0.0.1 --port 8081 -m .aula\qwen.gguf --alias qwen3-4b-instruct-2507 -ngl 99 -c 8192 -np 1 --no-webui

# 3. AI service (second terminal). Market.kz is the default and returns 503 until an export is imported
$env:AULA_SOURCE = "mebel_kz"    # development opt-in
.venv\Scripts\python -m uvicorn ai.api:app --host 127.0.0.1 --port 8001

# 4. Planner (third terminal)
cd frontend
npm ci
$env:VITE_AI_URL = "http://127.0.0.1:8001"
npm run dev                      # open http://localhost:5173/planner
```

Model and data files are not in Git. The local `.aula/` folder holds `qwen.gguf`, `llama/`, `model.onnx`, `tokenizer.json` and `aula.sqlite`, plus the research files `simmc.json`, `simmc2-devtest.json`, `instructscene/` (see below), and one sample scene's `boxes.npz`, `relations.npy` and `dataset_stats.txt`. Download Qwen3-4B-Instruct-2507 Q4_K_M GGUF and an ONNX export of `intfloat/multilingual-e5-small` with its `tokenizer.json` from their official Hugging Face repositories.

### Building the index

`python -m ai.ingest <source> <path> [--limit N]` imports one source. It prints accepted, missing-field and rejected counts, and replaces only that source.

```powershell
.venv\Scripts\python -m ai.ingest design ai\knowledge.json
.venv\Scripts\python -m ai.fetch_instructscene --out .aula\instructscene --revision c8cf0bd282699d56a7940ac588ea5e961b1260cb
.venv\Scripts\python -m ai.ingest instruct .aula\instructscene --limit 1000
.venv\Scripts\python -m ai.layout_stats .aula\instructscene      # rewrites ai\layout_stats.json
.venv\Scripts\python -m ai.ingest simmc .aula\simmc.json --limit 40
.venv\Scripts\python -m ai.ingest simmc2 .aula\simmc2-devtest.json --limit 40
.venv\Scripts\python -m ai.ingest mebel_kz pipeline\data\mebel_kz.json --limit 10000
.venv\Scripts\python -m ai.ingest market_kz path\to\authorized-export.csv --limit 10000   # when available
```

**InstructScene layout files.** The published `InstructScene.zip` is about 5 GB, mostly renders, point-cloud features and pickles. [`ai/fetch_instructscene.py`](../ai/fetch_instructscene.py) reads the zip's central directory over HTTP range requests. It downloads only `boxes.npz`, `relations.npy` and `dataset_stats.txt` (11,511 files, 45 MB unpacked, about a minute and a half). Each file is checked against the zip's CRC-32 and size. An interrupted run can be resumed. Pickle files are never fetched, and NumPy files are read with `allow_pickle=False`. `SOURCE.json` records the dataset revision and licence.

A Market.kz export needs `external_id`, `name`, `category` (one of the 10 categories), `price_kzt`, `width_cm`, `depth_cm`, `height_cm`, `url` (on `market.kz`) and `collected_at`. Optional columns are `color`, `material`, `style`, `subcategory`, `description`, `image_url` and `available`.

### Environment variables

| Variable | Default | Meaning |
|----------|---------|---------|
| `AULA_SOURCE` | `market_kz` | Catalogue used for recommendations: `market_kz` or `mebel_kz` |
| `AULA_PROVIDER` | `llama` | `llama` (llama.cpp OpenAI API) or `ollama` |
| `AULA_BASE_URL` | `http://127.0.0.1:8081` | Inference server |
| `AULA_MODEL` | `qwen3-4b-instruct-2507` | Model alias the server must list |
| `AULA_TIMEOUT` | `60` | Seconds per Qwen call (up to 300) |
| `AULA_TOP_K` | `3` | Knowledge documents per collection and results per category |
| `AULA_DATA` | `.aula` | Folder with model files and `aula.sqlite` |
| `AULA_CORS` | localhost:5173 and :4173 | Comma-separated browser origins |
| `VITE_AI_URL` | unset | Frontend: AI service URL. Unset means demo catalogue only |

No API keys are needed. Inference runs locally.

## 11. Verification

| Suite | Command | Needs | Result |
|-------|---------|-------|--------|
| AI service, isolated | `.venv\Scripts\python -m pytest ai\tests -q` | Nothing large: hashing encoder, scripted provider, fixture files | 141 passed |
| AI service, live | `.venv\Scripts\python -m pytest ai\tests -m live` | Qwen server, E5 files, real index with Mebel.kz | 4 passed |
| Frontend | `cd frontend; npm test` | — | 47 passed (3 live tests skipped) |
| Frontend ↔ service, live | `cd frontend; $env:AULA_LIVE_AI_URL="http://127.0.0.1:8001"; npx vitest run app/services/ai.live.test.ts` | Running AI service | 3 passed |
| Production build | `cd frontend; npm run build` | — | Passes |

The isolated suite covers ingestion and rejection reasons, cm → m conversion, provenance, retrieval filters, Qwen request format and error handling, the digit guard, English, Russian and Kazakh normalization, clarifications, budget caps, unavailable and oversized products, door and window zones, overlap checks, rotation conventions, explanation fallbacks, missing index, model and catalogue, and every endpoint. It also covers the InstructScene fetch on an in-memory zip (only layout files, resume, CRC failure, unsafe names), pair aggregation, the spacing measures and angle check, the statistics loader, and the solver prior. Isolated tests use the prototype constants unless a test passes statistics.

The live tests send the English and Russian example requests through the real model, embeddings and catalogue. They check that every returned product equals its indexed record. The frontend live test adds the returned set through the planner's own checks and saves it.

No formal model evaluation was carried out, as agreed for this stage: no nDCG, precision, recall or MRR is reported.

## 12. Known limitations

- Market.kz has no data until an authorized export arrives. Mebel.kz is a stand-in for development only.
- Only 40 turns from each SIMMC set are indexed. Retrieval quality from the dialogue collection is illustrative.
- InstructScene spacing comes from 3D-FRONT's synthetic, designer-made rooms, not measured Kazakhstan apartments. The medians replace hand-set constants; they are not ergonomic standards.
- Spatial wishes and extra constraints are extracted and shown but not enforced.
- Sets use a greedy search with a budget reserve. A valid set can be missed when many cheap options fail placement (40 tries per piece).
- Spelled-out numbers ("four by five metres") are ignored by the digit guard and planner values are used.
- Mebel.kz lists no styles and rarely materials, so these preferences are often "not confirmed".
- Colours in listings can disagree with product titles. The listing field is shown as given.
- Windows are supported by the service but not yet editable in the planner.
- Real products use generic or parametric stand-in models, never their own. Product-specific models and the 3D-FUTURE asset mapping remain open. A Hugging Face mirror offers a 26 GB `3D-FRONT.zip`; it was **not** used, because 3D-FRONT and 3D-FUTURE require an approved application.
- Warnings are in English. Reasons and questions follow the request's language.
- Rotations are quarter turns. Clearance in front of pieces is a soft score, not a hard rule, as in the prototype solver.

## 13. Next steps for the team

1. **Data:** obtain an authorized Market.kz export and import it. Apply for 3D-FRONT and 3D-FUTURE access, then validate `front_rooms`, `front` and `future` on real records. Index more SIMMC turns.
2. **Core API (Go):** proxy `/v1/recommendations`, `/v1/catalog` and `/v1/layout`, add authentication, and store projects server-side with listing snapshots. Port `geometry.verify` to the Go layout module, which becomes authoritative.
3. **Storage:** move `Index` to PostgreSQL and pgvector (`item_embeddings`) using the same four methods.
4. **Planner:** window and door editing, a "place set" preview, Kazakh interface strings.
5. **Model work:** build an evaluation set from SIMMC and team-written requests, then compare retrieval and extraction quality. Consider LoRA/QLoRA fine-tuning of the extraction step only after that baseline exists. Keep deterministic validation regardless.
