# aula AI service

RAG-enhanced Qwen recommendations grounded in an indexed furniture catalogue (DIP-29). Full documentation: [docs/ai-service.md](../docs/ai-service.md).

Run every command from the repository root.

```powershell
.venv\Scripts\pip install -r ai\requirements-dev.txt
.venv\Scripts\python -m pytest ai\tests -q              # isolated tests: need Go, no model
$env:AULA_SOURCE = "mebel_kz"                           # development opt-in; default is market_kz
cd core; go run ./cmd/server                            # Go core on :8080, in its own terminal
.venv\Scripts\python -m uvicorn ai.api:app --port 8001  # needs the Qwen server on :8081
.venv\Scripts\python -m pytest ai\tests -m live         # real Qwen, E5 and index
```

| Module | Responsibility |
|--------|----------------|
| `api.py` | FastAPI endpoints |
| `service.py` | Recommendation workflow |
| `provider.py` | Qwen and Gemini clients, prompts |
| `designer.py` | Whole-room requests through the Go designer |
| `lexicon.py` | Language detection, multilingual normalization |
| `index.py` | E5 embeddings, persistent vector index |
| `ranking.py` | Hard filters and content-based ranking |
| `geometry.py` | Client of the Go core, which places and checks furniture |
| `floorplan.py`, `dimensions.py`, `apartment.py` | Floor plan CNN, printed sizes, whole apartment |
| `training/` | Datasets and training of the placement model and the floor plan CNN |
| `catalog.py`, `datasets.py`, `ingest.py` | Catalogue and research dataset ingestion |
| `schemas.py`, `config.py` | Data contracts, `AULA_*` settings |

Model weights, datasets and `aula.sqlite` live in the ignored `.aula/` folder and are never committed.
