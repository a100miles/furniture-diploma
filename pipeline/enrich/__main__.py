"""CLI: python3 -m enrich --in raw.json --out enriched.json --report report.json"""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

from .pipeline import enrich_all
from .report import build_report, render_summary


def write_json(path: Path, data) -> None:
    """Stable serialisation: fixed key order from the producers, UTF-8, trailing newline."""
    path.parent.mkdir(parents=True, exist_ok=True)
    with open(path, "w", encoding="utf-8", newline="\n") as fh:
        json.dump(data, fh, ensure_ascii=False, indent=2)
        fh.write("\n")


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(prog="enrich", description="Enrich raw store catalogue rows.")
    ap.add_argument("--in", dest="src", required=True, help="raw store JSON (array of rows)")
    ap.add_argument("--out", required=True, help="enriched products JSON")
    ap.add_argument("--report", required=True, help="enrichment report JSON")
    args = ap.parse_args(argv)

    with open(args.src, encoding="utf-8") as fh:
        rows = json.load(fh)
    products, reasons = enrich_all(rows)
    report = build_report(products, reasons)
    write_json(Path(args.out), products)
    write_json(Path(args.report), report)
    print(render_summary(report))
    return 0


if __name__ == "__main__":
    sys.exit(main())
