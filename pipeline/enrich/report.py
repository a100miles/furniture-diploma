"""Enrichment report: counts, usable products, families and review items."""

from __future__ import annotations

import random
from collections import Counter, defaultdict
from typing import Any

MAX_REVIEW_ITEMS = 30
EXAMPLE_FAMILIES = 15
EXAMPLE_SEED = 20260101  # fixed: the report must be reproducible


def _sorted_counts(counter: Counter) -> dict[str, int]:
    return {str(k): counter[k] for k in sorted(counter, key=str)}


def build_report(products: list[dict], reasons: dict[str, list[str]]) -> dict[str, Any]:
    """Summarise an enrichment run. Pure and deterministic."""
    types = Counter(p["type"] for p in products)
    roles = Counter("null" if p["role"] is None else p["role"] for p in products)
    flags = Counter(f for p in products for f in p.get("flags", []))
    usable = Counter(
        p["role"] for p in products
        if p["role"] is not None and "needs_review" not in p.get("flags", [])
    )
    fam: dict[str, list[dict]] = defaultdict(list)
    for p in products:
        fam[p["family_id"]].append(p)
    size_dist = Counter(len(v) for v in fam.values())

    multi = sorted(fid for fid, v in fam.items() if len(v) > 1)
    rng = random.Random(EXAMPLE_SEED)
    chosen = sorted(rng.sample(multi, min(EXAMPLE_FAMILIES, len(multi))))
    examples = [
        {"family_id": fid, "size": len(fam[fid]),
         "names": [m["name"] for m in fam[fid][:4]]}
        for fid in chosen
    ]
    review = [
        {"id": p["id"], "name": p["name"], "type": p["type"], "reason": "; ".join(reasons[p["id"]])}
        for p in products if p["id"] in reasons
    ]
    unknown = Counter(p["source_category"] for p in products if p["type"] == "unknown")
    return {
        "total_products": len(products),
        "type_counts": _sorted_counts(types),
        "role_counts": _sorted_counts(roles),
        "flag_counts": _sorted_counts(flags),
        "usable_per_role": _sorted_counts(usable),
        "usable_total": sum(usable.values()),
        "unknown_count": types.get("unknown", 0),
        "unknown_share": round(types.get("unknown", 0) / max(1, len(products)), 4),
        "unknown_by_source_category": _sorted_counts(unknown),
        "family_count": len(fam),
        "family_size_distribution": {str(k): size_dist[k] for k in sorted(size_dist)},
        "example_families": examples,
        "dimension_swaps_fixed": flags.get("dims_swapped_fixed", 0),
        "needs_review_count": len(review),
        "needs_review_items": review[:MAX_REVIEW_ITEMS],
    }


def render_summary(report: dict[str, Any]) -> str:
    """Readable text version of the report for stdout."""
    out: list[str] = [f"Products: {report['total_products']}"]

    def block(title: str, mapping: dict) -> None:
        out.append(f"\n{title}")
        for k, v in mapping.items():
            out.append(f"  {k:<28} {v}")

    block("Types", report["type_counts"])
    block("Roles", report["role_counts"])
    block("Flags", report["flag_counts"])
    block(f"Usable by the designer (role set, no needs_review): {report['usable_total']}",
          report["usable_per_role"])
    out.append(f"\nUnknown: {report['unknown_count']} ({report['unknown_share'] * 100:.2f} %)")
    out.append(f"Dimension swaps fixed: {report['dimension_swaps_fixed']}")
    out.append(f"\nFamilies: {report['family_count']}")
    out.append("  size -> number of families: " + ", ".join(
        f"{k}:{v}" for k, v in report["family_size_distribution"].items()))
    out.append("\nExample families")
    for ex in report["example_families"]:
        out.append(f"  {ex['family_id']} (x{ex['size']})")
        for n in ex["names"]:
            out.append(f"      {n}")
    out.append(f"\nNeeds review: {report['needs_review_count']} (first {len(report['needs_review_items'])})")
    for it in report["needs_review_items"]:
        out.append(f"  {it['id']} | {it['name']} | {it['type']} | {it['reason']}")
    return "\n".join(out)
