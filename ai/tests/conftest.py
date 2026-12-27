"""Isolated fixtures: a hashing encoder, a scripted provider and a synthetic test catalogue.

Nothing here downloads data, loads E5 or calls Qwen. Placement runs in the real Go core. Products in fixtures/ are
test records with test URLs, used only to exercise the code paths.
"""
import hashlib
import json
import os
import re
import shutil
import socket
import subprocess
import time
from pathlib import Path

import httpx
import numpy as np
import pytest

from ai.config import Settings
from ai.index import Index, Unavailable
from ai.ingest import prepare
from ai.provider import Explanation
from ai.schemas import Extracted, Request

ROOT = Path(__file__).parents[2]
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


@pytest.fixture(scope="session")
def core(tmp_path_factory):
    """The real Go core on a free port: placement is tested as it runs, not against a copy of its rules."""
    go = shutil.which("go")
    assert go, "Install Go: the AI service asks the Go core to place furniture."
    folder = tmp_path_factory.mktemp("core")
    binary = folder / ("server.exe" if os.name == "nt" else "server")
    subprocess.run([go, "build", "-o", str(binary), "./cmd/server"], cwd=ROOT / "core", check=True)
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        address = f"127.0.0.1:{s.getsockname()[1]}"
    with (folder / "log.txt").open("w") as log:
        server = subprocess.Popen([binary, "-addr", address, "-shop", "demo", "-ai", "off"], cwd=ROOT / "core",
                                  stdout=log, stderr=log)
        try:
            with httpx.Client(base_url=f"http://{address}", timeout=30, trust_env=False) as client:
                for _ in range(100):
                    assert server.poll() is None, (folder / "log.txt").read_text()
                    try:
                        client.get("/healthz")
                        break
                    except httpx.ConnectError:
                        time.sleep(.1)
                yield client
        finally:
            server.terminate()
            server.wait(timeout=10)


@pytest.fixture(autouse=True)
def layout(core, monkeypatch):
    monkeypatch.setattr("ai.geometry.connection", lambda: core)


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
        if issubclass(schema, Explanation):
            made = self.explanation(data) if callable(self.explanation) else self.explanation or {
                "choices": [offer["facts"] for offer in data["offers"]], "advice": "Keep a clear path in front of the sofa."}
            try:
                return schema.model_validate(made)
            except ValueError as exc:
                raise Unavailable("Qwen returned invalid structured data. Please rephrase.") from exc
        raise AssertionError(f"unexpected schema {schema}")


def build_index(path: Path) -> Index:
    index = Index(path, HashEncoder())
    for source, file in (("market_kz", "market_kz_export.json"), ("simmc", "simmc_furniture.json")):
        docs, _ = prepare(source, FIXTURES / file, 100)
        index.replace(source, docs)
    docs, _ = prepare("design", KNOWLEDGE, 100)
    index.replace("design", docs)
    docs, _ = prepare("procthor", write_procthor(path.parent / "procthor"), 100)
    index.replace("procthor", docs)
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


ASSETS = {"Sofa": [("Sofa_1", 2.0, .8, .9)], "CoffeeTable": [("Coffee_Table_1", 1.0, .45, .6)],
          "TVStand": [("TV_Stand_1", 1.2, .6, .4)], "Bed": [("Bed_1", 1.6, 1.0, 2.0)],
          "SideTable": [("Side_Table_1", .5, .6, .4)], "HousePlant": [("Plant_1", .3, .8, .3)]}


def thing(kind, room, n, asset, x, z, rotation):
    return {"id": f"{kind}|{room}|{n}", "assetId": asset, "position": {"x": x, "y": .4, "z": z},
            "rotation": {"x": 0, "y": rotation, "z": 0}}


def living(room=2):
    """A sofa at the back wall facing +z, a coffee table 0.2 m in front, a TV stand 3 m away facing it."""
    return [thing("Sofa", room, 0, "Sofa_1", 2, .45, 0), thing("CoffeeTable", room, 1, "Coffee_Table_1", 2, 1.4, 0),
            thing("TVStand", room, 2, "TV_Stand_1", 2, 3.45, 180), thing("HousePlant", room, 3, "Plant_1", .3, .3, 0)]


def bedroom(room=3):
    """A bed facing +z with a nightstand 0.1 m from its side, level with the head."""
    return [thing("Bed", room, 0, "Bed_1", 2, 1, 0), thing("SideTable", room, 1, "Side_Table_1", 3.15, .2, 0)]


def write_procthor(folder: Path, houses=20, broken=0):
    """A ProcTHOR-shaped folder: asset-database.json and val.jsonl.gz."""
    import gzip
    folder.mkdir(parents=True, exist_ok=True)
    db = {kind: [{"assetId": a, "boundingBox": {"x": x, "y": y, "z": z}} for a, x, y, z in items]
          for kind, items in ASSETS.items()}
    (folder / "asset-database.json").write_text(json.dumps(db), encoding="utf8")
    with gzip.open(folder / "val.jsonl.gz", "wt", encoding="utf8") as f:
        for _ in range(houses):
            house = {"rooms": [{"id": "room|2", "roomType": "LivingRoom"}, {"id": "room|3", "roomType": "Bedroom"}],
                     "objects": living() + bedroom()}
            f.write(json.dumps(house) + "\n")
        for _ in range(broken):
            f.write(json.dumps({"rooms": [{"id": "room|2"}], "objects": []}) + "\n")
    return folder
