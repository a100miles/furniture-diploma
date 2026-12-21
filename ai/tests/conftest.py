"""Isolated fixtures: a hashing encoder, a scripted provider and a synthetic test catalogue.

Nothing here downloads data, loads E5 or calls Qwen. Products in fixtures/ are
test records with test URLs, used only to exercise the code paths.
"""
import hashlib
import json
import re
from pathlib import Path

import numpy as np
import pytest

from ai.config import Settings
from ai.index import Index, Unavailable
from ai.ingest import prepare
from ai.provider import Explanation
from ai.schemas import Extracted, Request

FIXTURES = Path(__file__).parent / "fixtures"
KNOWLEDGE = Path(__file__).parents[1] / "knowledge.json"


class HashEncoder:
    """Bag-of-words vectors: texts sharing words are similar. Deterministic and tiny."""
    name = "test-hash-encoder"

    def encode(self, texts, *, query):
        out = np.zeros((len(texts), 128), dtype="float32")
        for row, text in enumerate(texts):
            for word in re.findall(r"\w+", text.casefold()):
                out[row, int(hashlib.md5(word.encode()).hexdigest(), 16) % 128] += 1
            out[row, 0] += 1e-3
        return out / np.linalg.norm(out, axis=1, keepdims=True)


@pytest.fixture(autouse=True)
def prototype_spacing(monkeypatch):
    """Tests use the prototype score unless they pass spacing statistics explicitly."""
    monkeypatch.setattr("ai.geometry.spacing", lambda: {})


def need(category, colors=(), materials=(), style=None, quantity=1):
    return dict(category=category, quantity=quantity, colors=list(colors), materials=list(materials), style=style)


def extracted(**changes):
    base = dict(room_type=None, width_m=None, length_m=None, height_m=None, budget_kzt=None, needs=[],
                spatial=[], existing_furniture=[], constraints=[], missing=[])
    return {**base, **changes}


class MockProvider:
    """Returns scripted structured output and records every call."""

    def __init__(self, intent=None, explanation=None, fail=None, up=True):
        self.intent = intent or extracted()
        self.explanation = explanation
        self.fail = fail or set()
        self.up = up
        self.calls = []

    def available(self):
        return self.up

    def generate(self, task, data, schema):
        self.calls.append((schema.__name__, data))
        if schema.__name__ in self.fail:
            raise Unavailable("Qwen timed out. Retry or increase AULA_TIMEOUT.")
        if schema is Extracted:
            return Extracted.model_validate(self.intent)
        if schema is Explanation:
            if callable(self.explanation):
                return Explanation.model_validate(self.explanation(data))
            if self.explanation:
                return Explanation.model_validate(self.explanation)
            return Explanation(choices=[offer["facts"] for offer in data["offers"]],
                               advice="Keep a clear path in front of the sofa.")
        raise AssertionError(f"unexpected schema {schema}")


def build_index(path: Path) -> Index:
    index = Index(path, HashEncoder())
    for source, file in (("market_kz", "market_kz_export.json"), ("simmc", "simmc_furniture.json")):
        docs, _ = prepare(source, FIXTURES / file, 100)
        index.replace(source, docs)
    docs, _ = prepare("design", KNOWLEDGE, 100)
    index.replace("design", docs)
    docs, _ = prepare("front", FIXTURES / "front_scene.json", 100)
    index.replace("front", docs)
    docs, _ = prepare("instruct", write_instruct(path.parent / "instruct"), 100)
    index.replace("instruct", docs)
    return index


@pytest.fixture(scope="session")
def index(tmp_path_factory):
    return build_index(tmp_path_factory.mktemp("index") / "aula.sqlite")


@pytest.fixture
def settings(tmp_path):
    return Settings(data=tmp_path, source="market_kz", top_k=3)


ROOM = dict(width=4.0, length=3.5, height=2.7)


def request(query="Find a beige sofa", **changes):
    return Request.model_validate({"query": query, "room": ROOM, "budget": 600000, **changes})


def write_instruct(folder: Path):
    """A two-object InstructScene-shaped scene: sofa (0) and coffee table (1)."""
    folder.mkdir(parents=True, exist_ok=True)
    labels = ["armchair", "coffee_table", "sofa"]
    (folder / "dataset_stats.txt").write_text(json.dumps({"class_labels": labels}), encoding="utf8")
    np.savez(folder / "boxes.npz", scene_uid=np.array("scene-1"), scene_type=np.array("livingroom"),
             class_labels=np.eye(3)[[2, 1]], jids=np.array(["jid-sofa", "jid-table"]),
             translations=np.array([[0, 0, 0], [0, 0, 1.0]]), angles=np.array([[0.0], [0.0]]))
    np.save(folder / "relations.npy", np.array([[1, 2, 0], [0, 7, 1]]))
    return folder
