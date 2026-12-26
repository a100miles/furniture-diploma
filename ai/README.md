# aula AI service

RAG-enhanced Qwen recommendations grounded in an indexed furniture catalogue (DIP-29). Full documentation: [docs/ai-service.md](../docs/ai-service.md).

Run every command from the repository root.

```powershell
.venv\Scripts\pip install -r ai\requirements-dev.txt
.venv\Scripts\python -m pytest ai\tests -q              # isolated tests, no model needed
$env:AULA_SOURCE = "mebel_kz"                           # development opt-in; default is market_kz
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
| `geometry.py` | Placement and validation, reusing `backend/app/` |
| `catalog.py`, `datasets.py`, `ingest.py` | Catalogue and research dataset ingestion |
| `schemas.py`, `config.py` | Data contracts, `AULA_*` settings |

Model weights, datasets and `aula.sqlite` live in the ignored `.aula/` folder and are never committed.
