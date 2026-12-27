"""Does the ranking agree with people? Furniture searches from Amazon with grades given by people.

    python -m ai.evaluation.graded train                # to choose the bonus
    python -m ai.evaluation.graded test --out FILE      # once, for the report

People graded every product for its search: exact, substitute, complement or irrelevant (ESCI,
Reddy et al., 2022; pick_esci.py makes the file). Each system orders the same products of a search.

chance     a random order                      words      BM25 over the titles
meaning    E5, the encoder the service uses     bonus      E5 and a bonus for every requested colour,
                                                           material or style the listing confirms (ai.ranking)

Gains are those of the dataset's authors: exact 1, substitute 0.1, complement 0.01, irrelevant 0.
The searches are English and the products American: this checks the formula, not the Kazakh catalogue.
"""
import argparse
import json
import math
from collections import Counter
from pathlib import Path
from types import SimpleNamespace

import numpy as np

from ..config import Settings
from ..index import E5
from ..lexicon import WORD, clean
from ..ranking import BONUS, evidence
from ..wording import read

GAIN = {"E": 1, "S": .1, "C": .01, "I": 0}
TRIED = (0, .02, .05, .1, .15, .2, .3)
SPLITS = ("train", "test")


def ndcg(gains: np.ndarray, order: np.ndarray, k: int) -> float:
    weight = 1 / np.log2(np.arange(2, k + 2))
    top, best = gains[order[:k]], np.sort(gains)[::-1][:k]
    return float((top * weight[:len(top)]).sum() / (best * weight[:len(best)]).sum())


def bm25(query: str, titles: list[list[str]], rarity: dict[str, float], usual: float) -> np.ndarray:
    counts = [Counter(t) for t in titles]
    asked = set(WORD.findall(clean(query)))
    return np.array([sum(rarity.get(w, 0) * c[w] * 2.2 / (c[w] + 1.2 * (.25 + .75 * len(t) / usual)) for w in asked if w in c)
                     for c, t in zip(counts, titles)])


def confirmed(query: str, products: list[dict]) -> np.ndarray | None:
    """How many of the requested colour, material and style each listing confirms. None: nothing asked."""
    said = read(query)
    asked = {name: {v for look in (said.loose, *(s.look for s in said.spots)) for v in look[key]}
             for name, key in (("color", "colors"), ("material", "materials"), ("style", "style"))}
    if not any(asked.values()):
        return None
    items = [SimpleNamespace(name=p["title"], color=p["color"], material=None, style=None) for p in products]
    return np.array([sum(bool(evidence(i, name, keys)) for name, keys in asked.items() if keys) for i in items], float)


def vectors(cfg: Settings, folder: Path, searches: list[dict]) -> tuple[dict[str, np.ndarray], dict[str, np.ndarray]]:
    """Encoded once, then kept: encoding every title takes a few minutes."""
    file, texts = folder / "e5.npz", {p["id"]: f"{p['title']} {p['color'] or ''}".strip() for s in searches for p in s["products"]}
    if file.is_file():
        kept = np.load(file)
        products, queries = dict(zip(kept["ids"].tolist(), kept["products"])), dict(zip(kept["asked"].tolist(), kept["queries"]))
        if products.keys() == texts.keys():
            return products, queries
    encoder, ids = E5(cfg.data), sorted(texts, key=lambda i: len(texts[i]))  # texts of one length in one batch
    found = np.concatenate([encoder.encode([texts[i] for i in ids[n:n + 32]], query=False) for n in range(0, len(ids), 32)])
    asked = sorted({s["query"] for s in searches})
    said = np.concatenate([encoder.encode(asked[n:n + 32], query=True) for n in range(0, len(asked), 32)])
    np.savez(file, ids=np.array(ids), products=found, asked=np.array(asked), queries=said)
    return dict(zip(ids, found)), dict(zip(asked, said))


def interval(d: np.ndarray) -> str:
    means = np.random.default_rng(1).choice(d, (5000, len(d))).mean(1)
    return f"{d.mean():+.3f} [{np.percentile(means, 2.5):+.3f}, {np.percentile(means, 97.5):+.3f}]"


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("split", choices=SPLITS)
    parser.add_argument("--bonus", type=float, default=BONUS)
    parser.add_argument("--out", type=Path)
    args = parser.parse_args()
    cfg = Settings.load()
    folder = cfg.data / "esci"
    everything = [json.loads(line) for line in (folder / "furniture.jsonl").open(encoding="utf8")]
    products, queries = vectors(cfg, folder, everything)
    # How rare a word is comes from the titles alone, never from the grades.
    words = {p["id"]: WORD.findall(clean(p["title"])) for s in everything for p in s["products"]}
    seen = Counter(w for title in words.values() for w in set(title))
    rarity = {w: math.log(1 + (len(words) - n + .5) / (n + .5)) for w, n in seen.items()}
    usual = float(np.mean([len(t) for t in words.values()]))
    rng, rows = np.random.default_rng(1), []
    for s in (s for s in everything if s["split"] == args.split):
        gains = np.array([GAIN[p["grade"]] for p in s["products"]])
        meaning = np.stack([products[p["id"]] for p in s["products"]]) @ queries[s["query"]]
        match = confirmed(s["query"], s["products"])
        asked = match is not None
        match = match if asked else np.zeros(len(gains))
        scores = {"words": bm25(s["query"], [words[p["id"]] for p in s["products"]], rarity, usual), "meaning": meaning,
                  **{f"bonus {b:g}": meaning + b * match for b in dict.fromkeys(TRIED + (args.bonus,)) if b}}
        row = dict(id=s["id"], query=s["query"], asked=asked)
        for k in (5, 10):
            row[f"chance@{k}"] = float(np.mean([ndcg(gains, rng.permutation(len(gains)), k) for _ in range(200)]))
            for name, score in scores.items():
                row[f"{name}@{k}"] = ndcg(gains, np.argsort(-score, kind="stable"), k)
        for name, score in scores.items():
            row[f"{name} exact@5"] = float((gains[np.argsort(-score, kind="stable")[:5]] == 1).mean())
        row["chance exact@5"] = float((gains == 1).mean())
        rows.append(row)
    systems = ["chance", *scores]
    chosen = f"bonus {args.bonus:g}"
    for name, part in (("all searches", rows), ("a colour, material or style in the search", [r for r in rows if r["asked"]])):
        print(f"{args.split}, {name} ({len(part)})")
        for system in systems if args.split == "train" else ["chance", "words", "meaning", chosen]:
            print(f"  {system:11} nDCG@5 {np.mean([r[f'{system}@5'] for r in part]):.3f}  nDCG@10 {np.mean([r[f'{system}@10'] for r in part]):.3f}"
                  f"  exact@5 {np.mean([r[f'{system} exact@5'] for r in part]):.3f}")
        for a, b in (("meaning", "words"), (chosen, "meaning"), (chosen, "words")):
            print(f"  {a} - {b}, nDCG@5: {interval(np.array([r[f'{a}@5'] - r[f'{b}@5'] for r in part]))}")
    if args.out:
        args.out.write_text(json.dumps(rows, indent=1), encoding="utf8")


if __name__ == "__main__":
    main()
