"""Research adapters: ProcTHOR-10K layouts and SIMMC shopping dialogues.

ProcTHOR houses are procedurally generated (allenai/procthor-10k, Apache-2.0):
their arrangements follow ProcTHOR's generator rules, not measured homes. They
are used as layout statistics and pattern examples only; validity is always
decided by ai/geometry.py.
"""
import gzip
import json
import math
from collections import Counter
from pathlib import Path

from .schemas import Document

# ProcTHOR object types -> planner categories. A side table in a bedroom is a
# nightstand. Types without a planner category (lamps, plants, sinks) are left out.
TYPES = {
    "Sofa": "sofa", "ArmChair": "armchair", "CoffeeTable": "coffee_table", "TVStand": "tv_stand",
    "Bed": "bed", "SideTable": "side_table", "Dresser": "dresser", "ShelvingUnit": "bookshelf",
    "Desk": "desk", "DiningTable": "dining_table", "Chair": "chair", "Ottoman": "ottoman",
}
ROOMS = {"LivingRoom": "living room", "Bedroom": "bedroom", "Kitchen": "kitchen", "Bathroom": "bathroom"}
SPLITS = ("train", "val", "test")
FACING = math.cos(math.radians(45))  # "faces" = within 45 degrees of the front direction


def front(angle: float) -> tuple[float, float]:
    """Floor direction (x, z) of an object's front. ProcTHOR follows Unity: 0 degrees faces +z,
    and positive y-rotation turns toward +x. Checked on the data (ai.layout_stats records it)."""
    return math.sin(angle), math.cos(angle)


def asset_sizes(root: Path) -> dict[str, list[float]]:
    data = json.loads((root/"asset-database.json").read_text(encoding="utf8"))
    return {a["assetId"]: [a["boundingBox"][k] for k in "xyz"] for group in data.values() for a in group}


def house_rooms(house: dict, sizes: dict, key: str):
    """One row per room: planner-relevant objects with centre, facing and half-extents (metres)."""
    types = {r["id"].split("|")[1]: r["roomType"] for r in house["rooms"]}
    rooms: dict[str, list] = {}
    for o in house["objects"]:
        kind = TYPES.get(o["id"].split("|")[0])
        room = o["id"].split("|")[1]
        size = sizes.get(o["assetId"])
        if not kind or room not in types or not size:
            continue
        if kind == "side_table" and types[room] == "Bedroom":
            kind = "nightstand"
        p = o["position"]
        obj = dict(kind=kind, asset=o["assetId"], position=[p["x"], p["y"], p["z"]],
                   angle_rad=math.radians(o["rotation"]["y"]), half=[v / 2 for v in size])
        if not all(math.isfinite(v) for v in [*obj["position"], obj["angle_rad"], *obj["half"]]):
            raise ValueError("invalid_transform")
        rooms.setdefault(room, []).append(obj)
    for room, objects in sorted(rooms.items()):
        yield dict(kind="room", house=key, room=room, room_type=types[room], objects=objects)


def procthor_rooms(root: Path):
    """Rooms of every fetched split (see ai.fetch_procthor). A broken house becomes a rejected row."""
    sizes = asset_sizes(root)
    found = False
    for split in SPLITS:
        path = root/f"{split}.jsonl.gz"
        if not path.is_file():
            continue
        found = True
        with gzip.open(path, "rt", encoding="utf8") as f:
            for n, line in enumerate(f):
                try:
                    yield from house_rooms(json.loads(line), sizes, f"{split}:{n}")
                except (ValueError, KeyError, TypeError, IndexError, AttributeError) as exc:
                    yield dict(kind="rejected", reason=f"house: {str(exc)[:80]}")
    if not found:
        raise ValueError("no_procthor_splits")


def faces(a: dict, b: dict) -> bool:
    fx, fz = front(a["angle_rad"])
    dx, dz = b["position"][0] - a["position"][0], b["position"][2] - a["position"][2]
    d = math.hypot(dx, dz)
    return d > 0 and (fx * dx + fz * dz) / d >= FACING


def procthor_corpus(root: Path, minimum: int = 20):
    """Furniture pairs per room type, counted once per room and kept from `minimum` rooms.

    Each row records how many rooms contain both pieces and, for each piece, in
    how many of them it faces the nearest piece of the other kind. Facing uses
    the objects' own rotation, so "the sofa faces the TV stand" is meaningful.
    """
    counts, facing, totals = Counter(), Counter(), Counter()
    for row in procthor_rooms(root):
        if row["kind"] == "rejected":
            yield row
            continue
        room_type, objects = row["room_type"], row["objects"]
        totals[room_type] += 1
        kinds = sorted({o["kind"] for o in objects})
        for i, a in enumerate(kinds):
            for b in kinds[i + 1:]:
                counts[room_type, a, b] += 1
                for x, y in ((a, b), (b, a)):
                    others = [o for o in objects if o["kind"] == y]
                    if any(faces(o, min(others, key=lambda t: math.dist(o["position"][::2], t["position"][::2])))
                           for o in objects if o["kind"] == x):
                        facing[room_type, a, b, x] += 1
    for (room_type, a, b), n in sorted(counts.items()):
        if n >= minimum:
            yield dict(kind="aggregated-procedural", room_type=room_type, pair=[a, b], rooms=n,
                       total=totals[room_type], faces={a: facing[room_type, a, b, a], b: facing[room_type, a, b, b]})


def article(word: str) -> str:
    return ("an " if word[0] in "aeiou" else "a ") + word


def pattern(row):
    if row["kind"] == "rejected":
        raise ValueError(row["reason"])
    room = ROOMS.get(row["room_type"], row["room_type"])
    a, b = row["pair"]
    text = (f"{room} layouts: {row['rooms']} of {row['total']} procedurally generated ProcTHOR {room}s "
            f"contain {article(a.replace('_', ' '))} and {article(b.replace('_', ' '))}.")
    for x, y in ((a, b), (b, a)):
        if row["faces"][x] * 2 >= row["rooms"]:
            text += f" In {row['faces'][x]} of them the {x.replace('_', ' ')} faces the {y.replace('_', ' ')}."
    return Document(source="procthor", collection="spatial", text=text,
                    source_id=f"{row['room_type']}:{a}:{b}",
                    metadata={**row, "share": round(row["rooms"] / row["total"], 3)})


def dialogue_rows(data):
    for dialog in data["dialogue_data"]:
        previous = None
        for turn in dialog["dialogue"]:
            if dialog.get("domain",turn.get("domain",data.get("domain"))) != "furniture":
                continue
            yield dict(turn=turn,previous=previous,dialogue_idx=dialog["dialogue_idx"],split=data["split"])
            previous = turn.get("transcript")


def dialogue(source,row):
    turn = row["turn"]
    user,answer = turn["transcript"],turn["system_transcript"]
    if not user or not answer:
        raise ValueError("empty_turn")
    if source=="simmc":
        kind = "human-wizard-of-oz"
        acts = turn.get("turn_label")
    else:
        kind = "simulated-human-paraphrased"
        acts = turn.get("transcript_annotated")
    key = f"{row['split']}:{row['dialogue_idx']}:{turn['turn_idx']}"
    return Document(source=source,source_id=key,collection="dialogue",
        text=f"Furniture shopper: {user} Assistant: {answer}",
        metadata=dict(kind=kind,user=user,assistant=answer,previous=row["previous"],acts=acts))
