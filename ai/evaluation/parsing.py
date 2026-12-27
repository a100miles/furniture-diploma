"""How well a written request is understood.

    python -m ai.evaluation.parsing dev                  # while changing prompts and rules
    python -m ai.evaluation.parsing test --out FILE      # once, for the report

keywords  a simple word list, no language model        rules    the word rules of ai.wording, still no model
raw       the model's answer as it comes               service  what the planner uses: the model's answer
                                                                after the checks in ai.provider.extract
"""
import argparse
import json
import time
from collections import Counter, defaultdict
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from ..config import Settings
from ..index import Unavailable
from ..lexicon import COLORS, MATERIALS, STYLES, canonical, detect_language
from ..provider import connect, extract
from ..schemas import Extracted, Intent, Request
from ..service import budget_limit
from ..wording import price, settle
from .keywords import read
from .requests import Case, load

ROOM = dict(width=5, length=4, height=2.7)
PLENTY = 50_000_000  # a planner budget that never caps the amount in a request
FIELDS = ("pieces", "quantity", "color", "material", "style", "budget", "size")


def ask(text: str) -> Request:
    return Request(query=text, room=ROOM, budget=PLENTY)


def by_rules(text: str) -> Intent:
    """What the service would understand if the language model never answered. The size comes from the word list."""
    needs, avoid = settle([], text, None)
    found = read(text).model_dump() | dict(needs=[n.model_dump() for n in needs], budget_kzt=price(text))
    return Intent(**found, avoid=avoid, language=detect_language(text))


def pair(case: Case, intent) -> list | None:
    """Each wanted piece with a piece that was read, or None when the kinds differ.

    For a plain "table" the planner may also read nothing: it then asks which table is meant."""
    left, pairs = list(intent.needs), []
    if not left and case.wants and all(len(w.kinds) > 1 for w in case.wants) and case.traits[:1] != ("indirect",):
        return []
    for want in sorted(case.wants, key=lambda w: len(w.kinds)):
        found = next((n for n in left if n.category in want.kinds), None)
        if not found:
            return None
        left.remove(found)
        pairs.append((want, found))
    return None if left else pairs


def score(case: Case, intent, budget: int | None) -> dict[str, bool]:
    """Only what the source tells is judged. A colour nobody asked for counts as a mistake too."""
    pairs = pair(case, intent)
    out = dict(pieces=pairs is not None)
    if pairs is not None and pairs:
        if "quantity" not in case.unknown:
            out["quantity"] = all(w.quantity == n.quantity for w, n in pairs)
        out["color"] = all(set(w.colors) == {canonical(COLORS, v) for v in n.colors} for w, n in pairs)
        out["material"] = all(set(w.materials) == {canonical(MATERIALS, v) for v in n.materials} for w, n in pairs)
        out["style"] = all(w.style == canonical(STYLES, n.style) for w, n in pairs)
    if "limits" not in case.unknown:
        out["budget"] = budget == case.budget
        out["size"] = (intent.width_m, intent.length_m) == (case.size or (None, None))
    out["all"] = all(out.values())
    return out


class Recorder:
    """Keeps the model's own answer next to the checked one, or repeats a saved one."""
    def __init__(self, provider, saved: dict | None = None):
        self.provider, self.last = provider, Extracted(**saved) if saved else None

    def generate(self, *args):
        self.last = self.last or self.provider.generate(*args)
        return self.last


def run(cases: list[Case], provider, workers: int, saved: dict[str, dict] = {}) -> list[dict]:
    def one(case: Case) -> dict:
        row = dict(id=case.id, text=case.text, traits=case.traits)
        for name, intent in (("keywords", read(case.text)), ("rules", by_rules(case.text))):
            row[name] = score(case, intent, intent.budget_kzt)
        if provider:
            keep, start = Recorder(provider, saved.get(case.text)), time.perf_counter()
            try:
                checked = extract(keep, ask(case.text))
                cap = budget_limit(ask(case.text), checked, PLENTY)[0]
                row.update(service=score(case, checked, None if cap == PLENTY else cap), answer=checked.model_dump(mode="json"),
                           told=keep.last.model_dump(mode="json"))
                row["raw"] = score(case, Intent(**keep.last.model_dump(), language=detect_language(case.text)), keep.last.budget_kzt)
            except Unavailable as exc:
                row.update(service=dict(all=False, pieces=False), raw=dict(all=False, pieces=False), error=str(exc))
            row["seconds"] = round(time.perf_counter() - start, 2)
        return row

    with ThreadPoolExecutor(workers) as pool:
        return list(pool.map(one, cases))


def group(row: dict) -> str:
    return row["traits"][0] if row["traits"][0] != "composed" else f"composed {row['traits'][1]}"


def table(rows: list[dict], systems: list[str]) -> dict:
    """Shares in percent, over the requests where the question applies."""
    out = {}
    for name in dict.fromkeys(["everything", *map(group, rows)]):
        part = [r for r in rows if name in ("everything", group(r))]
        out[name] = {s: dict(requests=len(part), **{f: round(100 * sum(v) / len(v), 1) for f in ("all", *FIELDS)
                                                    if (v := [r[s][f] for r in part if f in r[s]])}) for s in systems}
    return out


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("split", choices=("dev", "test"))
    parser.add_argument("--each", type=int, default=60, help="requests per source and language")
    parser.add_argument("--workers", type=int, default=4)
    parser.add_argument("--out", type=Path)
    parser.add_argument("--no-model", action="store_true")
    parser.add_argument("--replay", type=Path, help="reuse the model's answers from an earlier --out file, to try other rules")
    parser.add_argument("--mistakes", type=int, default=0, help="print this many wrong readings (dev only)")
    args = parser.parse_args()
    cfg = Settings.load()
    provider = None if args.no_model else connect(cfg)
    saved = {r["text"]: r["told"] for r in json.loads(args.replay.read_text(encoding="utf8"))["rows"] if "told" in r} if args.replay else {}
    rows = run(load(cfg.data, args.split, args.each), provider, args.workers, saved)
    systems = ["keywords", "rules"] + ["raw", "service"] * bool(provider)
    result = table(rows, systems)
    for name, parts in result.items():
        print(name)
        for system, shares in parts.items():
            print(f"  {system:9}", " ".join(f"{k} {v:g}" for k, v in shares.items()))
    if provider:
        took = sorted(r["seconds"] for r in rows)
        print(f"seconds per request, {args.workers} at a time: median {took[len(took) // 2]}, 95% {took[int(len(took) * .95)]}")
    if args.split == "dev" and args.mistakes:
        key = systems[-1]
        wrong = [r for r in rows if not r[key]["all"]]
        print(Counter(f for r in wrong for f, ok in r[key].items() if not ok and f != "all"))
        for r in wrong[:args.mistakes]:
            told = r.get("answer") or {}
            print("-", r["id"], "|", r["text"], "|", [f for f, ok in r[key].items() if not ok and f != "all"], "|", r.get("error") or
                  [(n["category"], n["quantity"], n["colors"], n["materials"], n["style"]) for n in told.get("needs", [])],
                  told.get("budget_kzt"), told.get("width_m"), told.get("length_m"), told.get("existing_furniture"), told.get("constraints"))
    if args.out:
        args.out.parent.mkdir(parents=True, exist_ok=True)
        args.out.write_text(json.dumps(dict(split=args.split, model=cfg.model, shares=result, rows=rows), ensure_ascii=False, indent=1),
                            encoding="utf8")


if __name__ == "__main__":
    main()
