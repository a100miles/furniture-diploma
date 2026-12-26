"""Access to spec/taxonomy.json, the single source of truth for type ids and roles."""

from __future__ import annotations

import json
from functools import lru_cache
from pathlib import Path
from typing import Optional

# pipeline/enrich/taxonomy.py -> repository root is three levels up.
REPO_ROOT = Path(__file__).resolve().parents[2]
TAXONOMY_PATH = REPO_ROOT / "spec" / "taxonomy.json"


@lru_cache(maxsize=1)
def load_taxonomy(path: Optional[str] = None) -> dict:
    """Load the taxonomy once. Why: ids and roles must never be duplicated in code."""
    with open(path or TAXONOMY_PATH, encoding="utf-8") as fh:
        return json.load(fh)


def type_roles() -> dict[str, Optional[str]]:
    """Map type id -> role (None when the type has no role)."""
    return {t["id"]: t["role"] for t in load_taxonomy()["types"]}


def type_ids() -> set[str]:
    return set(type_roles())


def role_of(type_id: str) -> Optional[str]:
    """Role of a type; raises KeyError for an id that is not in the taxonomy."""
    return type_roles()[type_id]


def flag_names() -> set[str]:
    return set(load_taxonomy()["flags"])
