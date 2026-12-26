"""Test helpers: row factory and a stdlib validator for product.schema.json."""

from __future__ import annotations

import itertools
import json
import re
from typing import Any

from enrich.taxonomy import REPO_ROOT, load_taxonomy

_IDS = itertools.count(1)
SCHEMA_PATH = REPO_ROOT / "spec" / "schemas" / "product.schema.json"


def make_row(name: str, source_category: str, w: float, d: float, h: float, **extra: Any) -> dict:
    """A raw store row in the shape of mebel_kz.json."""
    row = {
        "store": "mebel_kz", "external_id": str(next(_IDS)),
        "category": "x", "name": name, "width_cm": w, "depth_cm": d, "height_cm": h,
        "price_kzt": 100000, "url": "https://mebel.kz/product/x",
        "scraped_at": "2026-10-23T17:11:41+00:00", "color": "Бежевый", "material": None,
        "source_category": source_category, "image_urls": ["https://cdn/x.jpg"],
    }
    row.update(extra)
    return row


def load_schema() -> dict:
    with open(SCHEMA_PATH, encoding="utf-8") as fh:
        return json.load(fh)


_JSON_TYPES = {
    "string": str, "integer": int, "number": (int, float), "array": list,
    "object": dict, "null": type(None), "boolean": bool,
}


def _type_ok(value: Any, expected: Any) -> bool:
    names = expected if isinstance(expected, list) else [expected]
    for n in names:
        py = _JSON_TYPES[n]
        if isinstance(value, bool) and n in ("integer", "number"):
            continue
        if isinstance(value, py):
            return True
    return False


def validate(value: Any, schema: dict, path: str = "$") -> list[str]:
    """Minimal JSON-schema validator: type, enum, pattern, minimum, items, min/maxItems,
    required, properties and additionalProperties (false or a schema)."""
    errs: list[str] = []
    if "type" in schema and not _type_ok(value, schema["type"]):
        return [f"{path}: expected {schema['type']}, got {type(value).__name__}"]
    if "enum" in schema and value not in schema["enum"]:
        errs.append(f"{path}: {value!r} not in enum {schema['enum']}")
    if "pattern" in schema and isinstance(value, str) and not re.search(schema["pattern"], value):
        errs.append(f"{path}: {value!r} does not match {schema['pattern']}")
    if "minimum" in schema and isinstance(value, (int, float)) and value < schema["minimum"]:
        errs.append(f"{path}: {value} < minimum {schema['minimum']}")
    if isinstance(value, list):
        if "minItems" in schema and len(value) < schema["minItems"]:
            errs.append(f"{path}: fewer than {schema['minItems']} items")
        if "maxItems" in schema and len(value) > schema["maxItems"]:
            errs.append(f"{path}: more than {schema['maxItems']} items")
        if "items" in schema:
            for i, item in enumerate(value):
                errs += validate(item, schema["items"], f"{path}[{i}]")
    if isinstance(value, dict):
        for key in schema.get("required", []):
            if key not in value:
                errs.append(f"{path}: missing required key {key!r}")
        props = schema.get("properties", {})
        extra = schema.get("additionalProperties", True)
        for key, v in value.items():
            if key in props:
                errs += validate(v, props[key], f"{path}.{key}")
            elif extra is False:
                errs.append(f"{path}: additional property {key!r}")
            elif isinstance(extra, dict):
                errs += validate(v, extra, f"{path}.{key}")
    return errs


def validate_product(product: dict) -> list[str]:
    """Schema errors plus the semantic rules the schema cannot express."""
    errs = validate(product, load_schema(), product.get("id", "?"))
    if errs:
        return errs
    tax = {t["id"]: t["role"] for t in load_taxonomy()["types"]}
    flags = set(load_taxonomy()["flags"])
    if product["type"] not in tax:
        errs.append(f"unknown type id {product['type']}")
    elif tax[product["type"]] != product["role"]:
        errs.append("role does not match taxonomy")
    for f in product.get("flags", []):
        if f not in flags:
            errs.append(f"flag {f!r} not in taxonomy")
    w, d, _ = product["dims_mm"]
    if w % 2 or d % 2:
        errs.append(f"width/depth not even: {product['dims_mm']}")
    shape = product["shape"]
    if shape["kind"] == "L":
        rects = shape.get("rects_mm", [])
        if len(rects) != 2:
            errs.append("L shape needs two rectangles")
        for x0, z0, x1, z1 in rects:
            if not (-w // 2 <= x0 < x1 <= w // 2 and -d // 2 <= z0 < z1 <= d // 2):
                errs.append(f"rectangle {[x0, z0, x1, z1]} outside bounding box")
    elif "rects_mm" in shape:
        errs.append("rect shape must not carry rects_mm")
    for k, v in product.get("confidence", {}).items():
        if not 0 <= v <= 1:
            errs.append(f"confidence {k}={v} outside [0, 1]")
    return errs
