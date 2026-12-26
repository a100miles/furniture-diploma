"""Learn a small spatial preference model from ProcTHOR train rooms.

    python -m ai.pair_ranker .aula/procthor

Each training comparison is the observed relation vs a displaced or turned
copy. A linear Bradley-Terry model scores relative orientation and alignment.
Neither negative samples nor learned scores decide whether a layout is legal.
"""
import argparse
import gzip
import json
import math
from functools import cache
from pathlib import Path

import numpy as np

from .datasets import asset_sizes, front, house_rooms
from .layout_stats import nearest, offset

PATH = Path(__file__).with_name("pair_weights.json")
PAIRS = {"tv_stand": ("sofa", 6.), "nightstand": ("bed", 2.5), "office_chair": ("desk", 1.8)}
FEATURES = ["ahead", "faces_anchor", "parallel", "lateral_offset", "axial_offset", "distance"]


def features(dx, dz, anchor_front, item_front):
    fx, fz = anchor_front
    ix, iz = item_front
    distance = max(.01, math.hypot(dx, dz))
    along = dx * fx + dz * fz
    return (along / distance, -(dx * ix + dz * iz) / distance, fx * ix + fz * iz,
            min(abs(dx * fz - dz * fx), 4.), min(abs(along), 4.), min(distance, 6.))


@cache
def weights():
    if not PATH.exists():
        return {}
    data = json.loads(PATH.read_text(encoding="utf8"))
    return data["weights"] if data["features"] == FEATURES else {}


def affinity(kind, spot, targets):
    """Small bounded bonus for more natural pairings, in solver coordinates."""
    if kind not in PAIRS or kind not in weights():
        return 0.
    other, _ = PAIRS[kind]
    target = min((p.placement for p in targets if p.item.category == other),
                 key=lambda p: math.hypot(p.x - spot.x, p.z - spot.z), default=None)
    if not target:
        return 0.
    values = features(spot.x - target.x, spot.z - target.z, front(math.radians(target.rotation)),
                      front(math.radians(spot.rotation)))
    score = sum(v * w for v, w in zip(values, weights()[kind], strict=True))
    return 1.5 * math.tanh(score / 3)


def comparisons(objects, kind, rng):
    other, radius = PAIRS[kind]
    anchors = [o for o in objects if o["kind"] == other]
    for obj in objects:
        if obj["kind"] != ("chair" if kind == "office_chair" else kind):
            continue
        a = nearest(obj, anchors, radius)
        if not a:
            continue
        dx, dz = offset(a, obj)
        f = front(a["angle_rad"])
        angle = obj["angle_rad"]
        actual = np.array(features(dx, dz, f, front(angle)))
        # Counterfactuals preserve either distance or orientation. Include
        # both small alignment errors and placements on the wrong side.
        quarter = rng.integers(1, 4) * math.pi / 2
        shift = rng.uniform(-.8, .8, 2)
        for x, z, turn in [(dx, dz, quarter), (-dz, dx, 0), (dz, -dx, 0),
                           (dx + shift[0], dz + shift[1], 0)]:
            yield actual - features(x, z, f, front(angle + turn))


def examples(root: Path, split: str):
    sizes = asset_sizes(root)
    rng = np.random.default_rng(29)
    rows = {kind: [] for kind in PAIRS}
    with gzip.open(root / f"{split}.jsonl.gz", "rt", encoding="utf8") as stream:
        for i, line in enumerate(stream):
            for room in house_rooms(json.loads(line), sizes, f"{split}:{i}"):
                for kind in rows:
                    rows[kind].extend(comparisons(room["objects"], kind, rng))
    return rows


def evaluate(root: Path, path: Path):
    """Held-out ranking against the same four kinds of perturbation, with ties split."""
    params = json.loads(path.read_text(encoding="utf8"))
    if params["features"] != FEATURES or params["split"] != "train":
        raise ValueError("Expected the train-split alignment model")
    stats = {}
    for kind, pairs in examples(root, "val").items():
        if not pairs or kind not in params["weights"]:
            continue
        delta = np.array(pairs) @ params["weights"][kind]
        wins = (delta > 1e-8).sum() + .5 * (np.abs(delta) <= 1e-8).sum()
        stats[kind] = dict(comparisons=len(pairs), wins=float(wins))
    return stats


def train(root: Path):
    from scipy.optimize import minimize
    from scipy.special import expit

    rows = examples(root, "train")
    learned = {}
    for kind, pairs in rows.items():
        if len(pairs) < 400:  # at least 100 observed pairs
            continue
        x = np.array(pairs)

        def loss(w):
            margins = x @ w
            return (np.logaddexp(0., -margins).mean() + .01 * (w @ w),
                    .02 * w - x.T @ expit(-margins) / len(x))

        result = minimize(loss, np.zeros(len(FEATURES)), jac=True)
        if not result.success:
            raise RuntimeError(result.message)
        learned[kind] = result.x.round(6).tolist()
    source = json.loads((root / "SOURCE.json").read_text(encoding="utf8"))
    return dict(dataset=source["houses"], split="train", license=source["license"], seed=29,
                features=FEATURES, observed={k: len(v) // 4 for k, v in rows.items()}, weights=learned)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", type=Path)
    parser.add_argument("--out", type=Path, default=PATH)
    parser.add_argument("--evaluate", action="store_true", help="evaluate the saved weights on val without retraining")
    args = parser.parse_args()
    if args.evaluate:
        scores = evaluate(args.root, args.out)
        total = sum(d["comparisons"] for d in scores.values())
        if not total:
            raise SystemExit("No comparable validation pairs.")
        print(json.dumps(scores))
        print(f'Weighted win rate: {sum(d["wins"] for d in scores.values()) / total:.2%}')
        raise SystemExit(0)
    report = train(args.root)
    args.out.write_text(json.dumps(report, indent=2) + "\n", encoding="utf8")
    print(report["observed"])
