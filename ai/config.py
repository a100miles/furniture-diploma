import os
from pathlib import Path
from typing import Literal

from pydantic import BaseModel, Field

from .schemas import Store


ENV = Path(__file__).resolve().parents[1] / ".env"
GEMINI_MODEL = "gemini-3.8-flash"


def load_env(path: Path = ENV):
    """Read the ignored .env of the repository root. Real environment variables win."""
    if path.is_file():
        for line in path.read_text(encoding="utf8").splitlines():
            key, sep, value = line.partition("=")
            if sep and not key.lstrip().startswith("#"):
                os.environ.setdefault(key.strip(), value.split(" #")[0].strip().strip("\"'"))


class Settings(BaseModel):
    """Every field can be set with AULA_<FIELD>, e.g. AULA_SOURCE=mebel_kz."""
    data: Path = Path(".aula")
    source: Store = "mebel_kz"
    provider: Literal["llama","ollama","gemini"] = "llama"  # gemini is the hosted API and needs GEMINI_API_KEY
    base_url: str = "http://127.0.0.1:8081"
    model: str = "qwen3-4b-instruct-2507"
    timeout: float = Field(default=60, gt=0, le=300)
    core_url: str = "http://127.0.0.1:8080"  # the Go core, core/cmd/server: furniture placement and room design
    top_k: int = Field(default=3, ge=1, le=10)
    # Comma-separated browser origins allowed to call the service directly.
    cors: str = "http://localhost:5173,http://127.0.0.1:5173,http://localhost:4173,http://127.0.0.1:4173"

    @classmethod
    def load(cls):
        load_env()
        found = {field: os.environ["AULA_" + field.upper()]
                 for field in cls.model_fields if "AULA_" + field.upper() in os.environ}
        if found.get("provider") == "gemini":
            found.setdefault("model", GEMINI_MODEL)
        return cls.model_validate(found)
