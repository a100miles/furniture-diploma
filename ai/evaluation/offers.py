"""Do the offers match the request? Compared with the filters a shopper can set by hand.

    python -m ai.evaluation.parsing test --out read.json      # the model reads every request once
    python -m ai.evaluation.offers test --read read.json

price        category and highest price, cheapest first (baseline B1 of docs/evaluation-plan.md)
price+style  the same with the planner's style filter (baseline B1s)
catalogue    the planner's catalogue search: word rules and meaning, no language model
search       the planner's AI search: understands the text, then ranks the catalogue

The filters get the right category, price and style, as if they were set without a mistake. Both searches
get the sentence only. Products are judged by their listing: price, size, colour, material. The style
is the planner's own estimate from words in the title, so on style the filter is right by definition.
Nobody graded these products: the figures say whether a request is met, not whether people like the offers.
"""
import argparse
import json
import math
import random
import sqlite3
from collections import defaultdict
from pathlib import Path

import numpy as np

from ..config import Settings
from ..geometry import fits_room
from ..index import E5, Index
from ..lexicon import hinted_styles
from ..ranking import evidence, rank, ruled_out
from ..schemas import Intent, Product, Room
from ..service import browse
from ..wording import read
from .parsing import PLENTY, ROOM, ask, pair
from .requests import Case, Want, composed

TOP = 5
STORE = "mebel_kz"
FLOOR = Room(**ROOM)


def styles(item: Product) -> set[str]:
    """What the planner's style filter goes by: a title that says nothing counts as modern."""
    return hinted_styles(item.name) or {"modern"}


def grade(item: Product, case: Case, want: Want, avoid: list[str]) -> int:
    """0: too expensive, too big, another kind or ruled out. 1: possible. 2: also everything asked for."""
    if item.category not in want.kinds or item.price_kzt > (case.budget or PLENTY) or not fits_room(item, FLOOR) or ruled_out(item, avoid):
        return 0
    asked = [bool(evidence(item, "color", set(want.colors)))] * bool(want.colors) + \
        [bool(evidence(item, "material", set(want.materials)))] * bool(want.materials) + [want.style in styles(item)] * bool(want.style)
    return 2 if all(asked) else 1


def gain(grades: list[int]) -> float:
    return sum((2 ** g - 1) / math.log2(i + 2) for i, g in enumerate(grades[:TOP]))


def compare(cases: list[Case], told: dict[str, dict], index: Index, items: list[Product], store: str = STORE) -> list[dict]:
    rows = []
    for case in cases:
        if not case.wants:
            continue
        intent = Intent(**told[case.id])
        read_as = {id(w): n for w, n in pair(case, intent) or []}
        avoid = read(case.text).avoid  # composed requests say this in one fixed way
        shown = browse(index, store, case.text, None, None, TOP * len(case.wants))
        for want in case.wants:
            fits = [i for i in items if i.category in want.kinds and i.price_kzt <= (case.budget or PLENTY)]
            fits.sort(key=lambda i: (i.price_kzt, i.id))
            need = read_as.get(id(want))
            cap = min(intent.budget_kzt or PLENTY, PLENTY)
            lists = {"price": fits, "price+style": [i for i in fits if not want.style or want.style in styles(i)],
                     "search": [c.product for c in rank(index, store, ask(case.text), need, cap, len(items), intent.avoid)] if need else []}
            best = sorted((grade(i, case, want, avoid) for i in fits), reverse=True)
            row = dict(id=case.id, kind=case.traits[2], lang=case.traits[1], possible=min(best.count(2), TOP))
            # One list for the whole sentence: with two pieces, only those of this kind can be right for this one.
            lists["catalogue"] = [p for p in shown if len(case.wants) == 1 or p.category in want.kinds]
            for name, found in lists.items():
                grades = [grade(i, case, want, avoid) for i in found[:TOP]]
                row[name] = dict(right=grades.count(2) / TOP, ndcg=gain(grades) / gain(best) if gain(best) else None,
                                 usable=sum(g > 0 for g in grades) / max(len(grades), 1) if grades else 0.)
            rows.append(row)
    return rows


def difference(rows, a: str, b: str, metric: str) -> str:
    """Mean difference with a 95% interval from 5,000 resamples of the requests."""
    by = defaultdict(list)
    for r in rows:
        if r[a][metric] is not None:
            by[r["id"]].append(r[a][metric] - r[b][metric])
    d = np.array([np.mean(v) for v in by.values()])
    means = np.random.default_rng(1).choice(d, (5000, len(d))).mean(1)
    return f"{d.mean():+.3f} [{np.percentile(means, 2.5):+.3f}, {np.percentile(means, 97.5):+.3f}]"


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("split", choices=("dev", "test"))
    parser.add_argument("--read", type=Path, required=True)
    parser.add_argument("--out", type=Path)
    args = parser.parse_args()
    cfg = Settings.load()
    saved = json.loads(args.read.read_text(encoding="utf8"))
    told = {r["id"]: r["answer"] for r in saved["rows"] if "answer" in r}
    cases = [c for c in composed(args.split, max(int(i.rsplit(":", 1)[1]) for i in told if i.startswith("en:")) + 1) if c.id in told]
    index = Index(cfg.data / "aula.sqlite", E5(cfg.data))
    with sqlite3.connect(cfg.data / "aula.sqlite") as db:
        items = [Product.model_validate_json(m) for (m,) in db.execute("SELECT metadata FROM docs WHERE source=?", (STORE,))]
    rows = compare(cases, told, index, items)
    systems = ("price", "price+style", "catalogue", "search")
    kinds = {"everything": lambda r: True, "colour, material or style asked": lambda r: r["kind"] in ("color", "material", "style", "two"),
             "style asked": lambda r: r["kind"] == "style", "a colour ruled out": lambda r: r["kind"] == "not",
             **{lang: (lambda r, l=lang: r["lang"] == l) for lang in ("en", "ru", "kk")}}
    out = {}
    for name, wanted in kinds.items():
        part = [r for r in rows if wanted(r)]
        out[name] = {s: {m: round(float(np.mean([r[s][m] for r in part if r[s][m] is not None])), 3) for m in ("ndcg", "right", "usable")} for s in systems}
        print(f"{name} ({len(part)} pieces), at best right@5 {np.mean([r['possible'] for r in part]) / TOP:.3f}")
        for s in systems:
            print(f"  {s:12} nDCG@5 {out[name][s]['ndcg']:.3f}  right@5 {out[name][s]['right']:.3f}  usable {out[name][s]['usable']:.3f}")
    for other in systems[:-1]:
        for metric in ("ndcg", "right"):
            print(f"search - {other}, {metric}: {difference(rows, 'search', other, metric)}")
    if args.out:
        args.out.write_text(json.dumps(dict(shares=out, rows=rows), indent=1), encoding="utf8")


if __name__ == "__main__":
    main()
