"""Pick the furniture searches out of Amazon's Shopping Queries dataset (ESCI, Apache-2.0).

    python -I ai/evaluation/pick_esci.py .aula/esci .aula/esci/furniture.jsonl     # needs pyarrow

Download shopping_queries_dataset_examples.parquet and shopping_queries_dataset_products.parquet from
https://github.com/amazon-science/esci-data first. People graded every product for its search as
exact (E), substitute (S), complement (C) or irrelevant (I). One output line is one search.
"""
import json
import re
import sys
from pathlib import Path

import pyarrow.compute as pc
import pyarrow.parquet as pq

PIECE = re.compile(r"\b(sofas?|couch(es)?|loveseats?|sectionals?|armchairs?|recliners?|(accent|lounge|office|desk|computer|gaming) chairs?|coffee tables?"
                   r"|(\w+ )?desks?|book ?(shel(f|ves)|cases?)|(bed frames?|platform beds?|(king|queen|full|twin)( size)? beds?)|night ?stands?|bedside tables?"
                   r"|tv (stands?|consoles?|units?)|media consoles?|entertainment cent(er|re)s?|wardrobes?|armoires?)\b", re.I)
# Things for furniture rather than furniture.
NOT_PIECE = re.compile(r"cover|sheet|pillow|cushion|\bmats?\b|\bpads?\b|lamp|light|organi[sz]er|toy|doll|dog|cat\b|pet|protector|\blegs?\b|\bfeet\b|hardware|skirt|comforter"
                       r"|blanket|bedding|\bset of|mattress|topper|riser|calendar|drawer pull|knob|handle|wheel|caster|\bparts?\b|replacement|repair|kit\b|tray|accessor"
                       r"|throw|game\b|book\b|fan\b|decor\b|clock|name ?plate|supplies|bell|phone|hanger|curtain|rail|canopy|liner|bags?\b|shoe|baby|kids|\bcar\b|truck|patio|outdoor"
                       r"|vacuum|statue|camera|sweat|plant|sign\b|supplies|chalk|whiteboard|monitor|keyboard", re.I)


def main():
    folder, out = Path(sys.argv[1]), Path(sys.argv[2])
    rows = pq.read_table(folder / "shopping_queries_dataset_examples.parquet",
                         columns=["query", "query_id", "product_id", "product_locale", "esci_label", "split"],
                         filters=pc.field("product_locale") == "us").to_pylist()
    searches = {}
    for r in rows:
        if PIECE.search(r["query"]) and not NOT_PIECE.search(r["query"]):
            s = searches.setdefault(r["query_id"], dict(id=r["query_id"], query=r["query"], split=r["split"], products={}))
            s["products"][r["product_id"]] = r["esci_label"]
    wanted = {p for s in searches.values() for p in s["products"]}
    names = ["product_id", "product_title", "product_bullet_point", "product_brand", "product_color", "product_locale"]
    found = {}
    for batch in pq.ParquetFile(folder / "shopping_queries_dataset_products.parquet").iter_batches(columns=names, batch_size=65536):
        keep = pc.and_(pc.equal(batch["product_locale"], "us"), pc.is_in(batch["product_id"], value_set=pc.cast(list(wanted), "string")))
        for p in batch.filter(keep).to_pylist():
            found[p["product_id"]] = dict(title=p["product_title"], color=p["product_color"], brand=p["product_brand"],
                                          about=(p["product_bullet_point"] or "")[:400])
    kept = 0
    with out.open("w", encoding="utf8") as f:
        for s in searches.values():
            s["products"] = [dict(id=p, grade=g, **found[p]) for p, g in s["products"].items() if p in found]
            grades = {p["grade"] for p in s["products"]}
            if len(s["products"]) >= 8 and "E" in grades and len(grades) > 1:  # else every order is equally good
                f.write(json.dumps(s, ensure_ascii=False) + "\n")
                kept += 1
    print(f"{len(searches)} furniture searches, {kept} kept, {len(found)} products")


main()
