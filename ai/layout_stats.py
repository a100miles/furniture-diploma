"""Spacing statistics measured in furnished rooms, for the Go solver's rules.

    python -m ai.layout_stats .aula/train/rooms/train.jsonl   # designers' rooms, ai/training/rooms.py
    python -m ai.layout_stats .aula/procthor --out other.json # procedurally generated houses

Each measure is a scalar that does not depend on rotation conventions, for
example the gap between the front of a sofa and the near edge of its coffee
table. Only pairs within the plausible range in BOUNDS are kept, so a mislabeled
object cannot shift a median. The committed JSON holds aggregates only (counts,
quartiles) with the dataset's provenance and licence. core/internal/arrange
aims for the medians when at least 30 pairs were measured. They never decide
validity.
"""
import argparse
import json
import math
from datetime import datetime, timezone
from pathlib import Path

import numpy as np

from .datasets import procthor_rooms
from .fetch_spatiallm import REPO, REVISION

# measure -> (description, lowest, highest plausible value in metres). Gaps may be
# slightly negative: bounding boxes include headboards and armrests wider than the
# frame, so touching pieces can overlap a little. The solver aims for 0 then.
BOUNDS = {
    "coffee_table_gap": ("front of a sofa to the near edge of the coffee table in front of it", -0.3, 1.2),
    "armchair_table_distance": ("armchair centre to the nearest coffee table centre", 0.4, 3.0),
    "tv_sofa_distance": ("tv stand centre to the nearest sofa centre", 1.0, 6.0),
    "nightstand_bed_gap": ("side of a bed to the near edge of a nightstand beside its head half", -0.3, 0.6),
}
PATH = Path(__file__).parents[1] / "core/internal/arrange/data/spacing.json"


def front(angle: float, sign: int = 1) -> tuple[float, float]:
    """Front direction on the floor (x, z): +z at angle 0; sign picks the turning direction."""
    return math.sin(sign * angle), math.cos(sign * angle)


def extent(obj: dict, d: tuple[float, float], sign: int = 1) -> float:
    """Half-length of the object's footprint along unit direction d."""
    fx, fz = front(obj["angle_rad"], sign)
    rx, rz = fz, -fx
    return abs(d[0] * rx + d[1] * rz) * obj["half"][0] + abs(d[0] * fx + d[1] * fz) * obj["half"][2]


def offset(a: dict, b: dict) -> tuple[float, float]:
    return b["position"][0] - a["position"][0], b["position"][2] - a["position"][2]


def nearest(obj: dict, others: list[dict], limit: float):
    best = min(others, key=lambda o: math.dist(obj["position"][::2], o["position"][::2]), default=None)
    return best if best and math.dist(obj["position"][::2], best["position"][::2]) <= limit else None


def measure(objects: list[dict], sign: int = 1) -> dict[str, list[float]]:
    """Every measure present in one scene."""
    of = lambda kind: [o for o in objects if o["kind"] == kind]  # noqa: E731
    out = {k: [] for k in BOUNDS}
    for sofa in of("sofa"):
        f = front(sofa["angle_rad"], sign)
        ahead = [t for t in of("coffee_table") if sum(a * b for a, b in zip(offset(sofa, t), f)) > 0]
        table = nearest(sofa, ahead, 2.5)
        if table:
            along = sum(a * b for a, b in zip(offset(sofa, table), f))
            out["coffee_table_gap"].append(along - sofa["half"][2] - extent(table, f, sign))
    for chair in of("armchair"):
        table = nearest(chair, of("coffee_table"), 3.0)
        if table:
            out["armchair_table_distance"].append(math.hypot(*offset(chair, table)))
    for tv in of("tv_stand"):
        sofa = nearest(tv, of("sofa"), 6.0)
        if sofa:
            out["tv_sofa_distance"].append(math.hypot(*offset(tv, sofa)))
    for stand in of("nightstand"):
        bed = nearest(stand, of("bed"), 2.5)
        if bed:
            fx, fz = front(bed["angle_rad"], sign)
            right = (fz, -fx)
            side = sum(a * b for a, b in zip(offset(bed, stand), right))
            along = sum(a * b for a, b in zip(offset(bed, stand), (fx, fz)))
            # Beside the bed: level with the head half (not at the foot or across the room).
            if -bed["half"][2] - .2 <= along <= 0:
                out["nightstand_bed_gap"].append(abs(side) - bed["half"][0] - extent(stand, right, sign))
    return out


def facing_share(rooms, sign: int) -> float:
    """Share of sofa / TV stand pairs in a room that face each other: checks the angle convention."""
    hits = total = 0
    for objects in rooms:
        for sofa in (o for o in objects if o["kind"] == "sofa"):
            for tv in (o for o in objects if o["kind"] == "tv_stand"):
                d = math.hypot(*offset(sofa, tv)) or 1.0
                for a, b, k in ((sofa, tv, 1), (tv, sofa, -1)):
                    total += 1
                    hits += k * sum(x * y for x, y in zip(offset(sofa, tv), front(a["angle_rad"], sign))) / d > .7
    return hits / total if total else 0.0


def summarize(values: list[float], low: float, high: float) -> dict:
    kept = np.array([v for v in values if low <= v <= high])
    if not len(kept):
        return dict(n=0, measured=len(values))
    p25, median, p75 = (round(float(v), 3) for v in np.percentile(kept, [25, 50, 75]))
    return dict(n=int(len(kept)), measured=len(values), p25=p25, median=median, p75=p75)


def procthor(root: Path) -> tuple[list, dict, dict]:
    rooms, counts = [], {}
    for row in procthor_rooms(root):
        if row["kind"] != "rejected":
            rooms.append(row["objects"])
            counts[row["room_type"]] = counts.get(row["room_type"], 0) + 1
    source = json.loads((root / "SOURCE.json").read_text(encoding="utf8")) if (root / "SOURCE.json").exists() else {}
    return rooms, counts, dict(source="ProcTHOR-10K", dataset=source.get("houses"), revision=source.get("houses_commit"),
                               license="Apache-2.0. Aggregates only.")


def designed(path: Path) -> tuple[list, dict, dict]:
    """Rooms of ai/training/rooms.py, already in the solver's frame."""
    rooms, counts = [], {}
    with path.open(encoding="utf8") as lines:
        for line in lines:
            row = json.loads(line)
            rooms.append([dict(kind=p["category"], position=[p["x"], 0, p["z"]], angle_rad=math.radians(p["rotation"]),
                               half=[p["width"] / 2, p["height"] / 2, p["depth"] / 2]) for p in row["pieces"]])
            counts[row["kind"]] = counts.get(row["kind"], 0) + 1
    return rooms, counts, dict(source="designers' rooms", dataset="https://huggingface.co/datasets/" + REPO, revision=REVISION,
                               split=path.stem, license="CC BY-NC 4.0. Aggregates only.")


def build(path: Path) -> dict:
    rooms, counts, provenance = designed(path) if path.suffix == ".jsonl" else procthor(path)
    if not rooms:
        raise SystemExit(f"No rooms in {path}.")
    # Use the angle sign under which sofas and TV stands face each other; record the evidence.
    shares = {sign: facing_share(rooms, sign) for sign in (1, -1)}
    sign = max(shares, key=shares.get)
    values = {k: [] for k in BOUNDS}
    for objects in rooms:
        for key, found in measure(objects, sign).items():
            values[key] += found
    return dict(
        **provenance, generated_at=datetime.now(timezone.utc).isoformat(timespec="seconds"),
        rooms=dict(sorted(counts.items(), key=lambda kv: -kv[1])), angle_sign=sign,
        sofa_tv_facing_share=round(shares[sign], 3),
        measures={k: dict(description=d, bounds=[lo, hi], **summarize(values[k], lo, hi))
                  for k, (d, lo, hi) in BOUNDS.items()})


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("rooms", type=Path, help="rooms .jsonl or a ProcTHOR folder")
    parser.add_argument("--out", type=Path, default=PATH)
    args = parser.parse_args()
    report = build(args.rooms)
    args.out.write_text(json.dumps(report, indent=2) + "\n", encoding="utf8")
    print(json.dumps(report, indent=2))


if __name__ == "__main__":
    main()
