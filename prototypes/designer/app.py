# /// script
# requires-python = ">=3.12"
# dependencies = ["pillow>=12.1"]
# ///
"""End-to-end room designer: wishes -> concept -> real products -> solver -> 3D room.

Run: uv run prototypes/designer/app.py   (see README.md)
The Gemini client and the photo/embedding cache come from ../moodboard/server.py.
"""

import base64
import binascii
import hashlib
import io
import json
import math
import os
import re
import subprocess
import sys
import tempfile
import time
import traceback
import uuid
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
from http.server import ThreadingHTTPServer
from pathlib import Path

from PIL import Image

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent.parent
sys.path.insert(0, str(HERE.parent / "moodboard"))
import generic  # noqa: E402
import server as base  # noqa: E402
from server import INTEGER, NUMBER, PRODUCTS, STRING, UserError, arr, image_part, obj  # noqa: E402

RUNS = HERE / ".cache/runs"
SOLVER = HERE / ".cache/designer"
THREE = ROOT / "frontend/node_modules/three"

OPTIONS = 6  # real products per role shown to the image model
JUDGED = 16  # products per role scored by the vision model
GOOD = 5  # taste score from which a product is worth using
LIMIT = {"shelving": 1, "wardrobe": 1}  # the solver would fill free walls with more of them
CORE = {"living_room": ["sofa"], "bedroom": ["bed", "wardrobe"], "office": ["desk", "office_chair"]}
NEEDS = {"coffee_table": "sofa", "nightstand": "bed", "office_chair": "desk"}
ACTIVITIES = ["sleep", "work", "tv", "reading", "guests"]
# Usual part of the budget per role; used as a price ceiling, not as a target.
SHARE = {"sofa": 40, "bed": 35, "wardrobe": 30, "desk": 20, "tv_stand": 16, "armchair": 16, "office_chair": 14,
         "dresser": 14, "shelving": 10, "nightstand": 10, "coffee_table": 9}
ROLES = list(SHARE)
TYPES = {"sofa": {"sofa.straight", "sofa.corner", "sofa.modular"}, "bed": {"bed.single", "bed.double"},
         "wardrobe": {"wardrobe.hinged", "wardrobe.sliding"}, "desk": {"desk.standard"},
         "shelving": {"shelving.open", "cabinet.display"}}
BOOLEAN = {"type": "BOOLEAN"}


ALL_ROLES = ROLES + generic.ROLES
# Fixed kinds of rooms bring their core furniture; a studio has only what was asked for.
PURPOSES = [*CORE, "studio", "kitchen"]
# How products are chosen: from the words of the brief, by likeness to a generated picture,
# or by comparing whole sets of real products. The solver is the same for all.
METHODS = ("text", "image", "sets")


def enum(values: list[str]) -> dict:
    return {"type": "STRING", "enum": values}


# --- Storage ------------------------------------------------------------------


def folder(run_id: object) -> Path:
    if not isinstance(run_id, str) or not re.fullmatch(r"[0-9a-f]{12}", run_id) or not (RUNS / run_id).is_dir():
        raise UserError("This design does not exist.")
    return RUNS / run_id


def load(path: Path) -> dict | None:
    return json.loads(path.read_text()) if path.exists() else None


def design_file(path: Path, concept: int, method: str) -> Path:
    return path / f"design{concept}{'' if method == 'image' else '-' + method}.json"


def chosen_method(value: object) -> str:
    if value not in METHODS:
        raise UserError("Unknown way of choosing furniture.")
    return value


def save(path: Path, data: object) -> None:
    base.write(path, json.dumps(data, ensure_ascii=False).encode())


# --- Real products ------------------------------------------------------------


def eligible(piece: dict, run: dict) -> list[dict]:
    """Products of the role that fit the room, the door and the role's part of the budget, one per family."""
    role, room, brief = piece["role"], run["room"], run["brief"]
    sides = sorted((run["width"], run["length"]))
    door = next(o for o in room["openings"] if o["kind"] == "door")
    allowed = TYPES.get(role)
    if role == "bed" and brief["occupants"] > 1:
        allowed = {"bed.double"}
    count = 2 if role == "nightstand" and brief["occupants"] > 1 else 1
    ceiling = 1.4 * brief["budget_kzt"] * SHARE[role] / sum(SHARE[r] for r in brief["roles"]) / count

    def fits(p: dict) -> bool:
        w, d, _ = p["dims_mm"]
        if p["role"] != role or allowed and p["type"] not in allowed or "needs_review" in p.get("flags", []):
            return False
        if max(w, d) > sides[1] or min(w, d) > sides[0] or w * d > 0.25 * sides[0] * sides[1]:
            return False
        if role in ("sofa", "armchair"):  # delivered assembled, must pass the door (rule H8)
            a, b, _ = sorted(p["dims_mm"])
            return a <= door["width_mm"] - 20 and b <= 2000
        return True

    families: dict[str, tuple[float, dict]] = {}
    for p in filter(fits, PRODUCTS.values()):
        distance = base.color_distance(piece["color_hex"], p.get("color_hex"))
        if p["family_id"] not in families or distance < families[p["family_id"]][0]:
            families[p["family_id"]] = (distance, p)
    ranked = [p for _, p in sorted(families.values(), key=lambda t: (t[0], t[1]["id"]))]
    affordable = [p for p in ranked if p["price_kzt"] <= ceiling]
    if len(affordable) < 8:
        affordable = sorted(ranked, key=lambda p: p["price_kzt"])[:12]
    cheapest = sorted(affordable, key=lambda p: p["price_kzt"])[:12]
    closest = [p for p in affordable if p not in cheapest]
    return cheapest + closest[: base.PREFILTER - len(cheapest)]


def embed_text(text: str) -> list[float]:
    response = base.gemini(base.EMBED_MODEL, "embedContent", {
        "content": {"parts": [{"text": text}]}, "outputDimensionality": 768})
    return response["embedding"]["values"]


def rank(query: list[float], products: list[dict]) -> list[dict]:
    vectors = base.product_vectors(products)
    return sorted((p for p in products if p["id"] in vectors), key=lambda p: -base.cosine(query, vectors[p["id"]]))


def measured_color(product: dict) -> str:
    """Main colour of the item in its photo; the store's colour names are too coarse."""
    image = base.photo(product)
    if not image:
        return product.get("color_hex") or "#b9b2a6"
    image.thumbnail((120, 120))
    w, h = image.size
    background = image.getpixel((1, 1))
    pixels = [c for c in image.crop((w // 6, h // 6, w * 5 // 6, h * 5 // 6)).get_flattened_data()
              if sum(abs(a - b) for a, b in zip(c, background)) > 36]
    if len(pixels) < 100:
        return product.get("color_hex") or "#e9e6e0"
    common = Counter(tuple(v // 24 for v in c) for c in pixels).most_common(1)[0][0]
    group = [c for c in pixels if tuple(v // 24 for v in c) == common]
    return "#" + "".join(f"{sum(c[i] for c in group) // len(group):02x}" for i in range(3))


# --- Step 1: brief, real options, concept images ---------------------------------


def make_room(body: dict) -> tuple[dict, int, int]:
    width, length = (round(base.number(body, k, 2, 12) * 100) * 10 for k in ("width", "length"))
    openings = []
    for kind, low, high in (("door", 0.7, 1.6), ("window", 0.5, 4)):
        wall = int(base.number(body, f"{kind}_wall", 0, 3))
        size = round(base.number(body, f"{kind}_width", low, high) * 1000)
        wall_length = (width, length)[wall % 2]
        # Walls run clockwise; the page counts from the left or from the top.
        flip = wall in (2, 3)
        margin = size // 2 + 100
        if wall_length < 2 * margin:
            raise UserError(f"The {kind} is too wide for its wall.")
        position = base.number(body, f"{kind}_position", 0, 100) / 100
        position = 1 - position if flip else position
        opening = {"kind": kind, "wall": wall, "offset_mm": round(margin + position * (wall_length - 2 * margin)), "width_mm": size}
        openings.append(opening | ({"opens": "in", "height_mm": 2000} if kind == "door" else {"sill_mm": 850, "height_mm": 1450}))
    a, b = openings
    if a["wall"] == b["wall"] and abs(a["offset_mm"] - b["offset_mm"]) < (a["width_mm"] + b["width_mm"]) / 2 + 100:
        raise UserError("The door and the window overlap. Move one of them.")
    room = {"polygon_mm": [[0, 0], [width, 0], [width, length], [0, length]], "height_mm": 2700, "openings": openings}
    return room, width, length


def describe_openings(room: dict) -> str:
    lines = []
    for o in room["openings"]:
        x0, z0, x1, z1 = generic.strip(room, o, 0)
        side = ("top", "right", "bottom", "left")[o["wall"]]
        lines.append(f"{o['kind']} in the {side} wall, centre at x={(x0 + x1) / 2000:.1f}, y={(z0 + z1) / 2000:.1f}")
    return "; ".join(lines)


def write_brief(text: str, room: dict, budget: int, count: int) -> dict:
    width, length = room["polygon_mm"][2]
    brief = base.ask_json([{"text": f"""You are an interior designer. Plan one room and propose {count} clearly different concepts for it.

Client's wishes: {json.dumps(text, ensure_ascii=False)}
Room: {width / 1000} x {length / 1000} m ({width * length / 1e6:.1f} m2). Furniture budget: {budget} KZT.
Floor plan in metres, seen from above: x goes right from 0 to {width / 1000}, y goes down from 0 to {length / 1000}. {describe_openings(room)}.

Furniture comes from a mass-market store (prices in KZT):
{base.price_guide()}

"kitchen" (cabinets with fridge, sink and hob) and "dining_table" (with chairs) are not sold there. They are generated separately, outside the budget.

- "purpose": "studio" when the room combines functions, for example kitchen and bedroom. "unsupported" for bathrooms, hallways and children's rooms.
- "roles": all furniture the room should have. If the client lists the furniture, use exactly that list. Otherwise choose what is needed within the budget and without crowding: about 3-4 roles under 12 m2, 4-6 in larger rooms.
- "must_have": only the roles the client explicitly asks for.
- "positions": only for items whose place the client describes. Give the wished centre of the item on the floor plan. Work out phrases like "opposite the door" or "at the other end of the door wall" from the plan. Large items stand with their back to a wall. Leave it empty when the client says nothing about places.
- "centre_clear": true only when the client wants the middle of the room empty.
- "layout": one or two English sentences that describe where everything stands, consistent with "positions". Empty if there are none.
- "activities": what happens in the room.
- Concepts must differ in palette, materials and mood while still matching the wishes and practical needs (pets, work, storage).
- "pieces": one entry for every role in "roles", also the generated ones, with simple shapes and materials that a mass-market store really sells. "description" is English: shape, material, colour, legs. "color_hex" is the colour of the piece.
- "atmosphere" is English: walls, floor, textiles, light and decor.
- "name" and "summary" (one or two plain sentences) use the language of the client's wishes."""}], obj(
        purpose=enum([*PURPOSES, "unsupported"]), occupants=INTEGER, activities=arr(enum(ACTIVITIES)),
        roles=arr(enum(ALL_ROLES)), must_have=arr(enum(ALL_ROLES)),
        positions=arr(obj(role=enum(ALL_ROLES), x=NUMBER, y=NUMBER)), centre_clear=BOOLEAN, layout=STRING,
        concepts=arr(obj(name=STRING, summary=STRING, atmosphere=STRING,
                         pieces=arr(obj(role=enum(ALL_ROLES), description=STRING, color_hex=STRING)))),
    ))
    if brief["purpose"] not in PURPOSES:
        raise UserError("Bathrooms, hallways and children's rooms are not supported yet.")
    if not brief["concepts"]:
        raise UserError("Gemini proposed no concepts. Please try again.")
    roles = list(dict.fromkeys(CORE.get(brief["purpose"], []) + brief["must_have"] + brief["roles"]))
    if "desk" in roles and "office_chair" not in roles:
        roles.append("office_chair")
    roles = [r for r in roles if NEEDS.get(r, r) in roles]
    brief["generated"] = [r for r in roles if r in generic.ROLES]
    brief["roles"] = [r for r in roles if r in ROLES]
    if not roles:
        raise UserError("No furniture was recognised in the request. Name what the room should have.")
    brief["near"] = {p["role"]: [round(min(max(p["x"] * 1000, 0), width)), round(min(max(p["y"] * 1000, 0), length))]
                     for p in brief.pop("positions") if p["role"] in roles}
    brief["must_have"] = [r for r in dict.fromkeys(brief["must_have"]) if r in brief["roles"]]
    brief["occupants"] = min(6, max(1, brief["occupants"]))
    brief["budget_kzt"] = budget
    return brief


def make_concepts(body: dict) -> dict:
    text = str(body.get("text", "")).strip()[:2000]
    if not text:
        raise UserError("Describe the room you want first.")
    method = chosen_method(body.get("method", "image"))
    room, width, length = make_room(body)
    budget, count = int(base.number(body, "budget", 50_000, 100_000_000)), int(base.number(body, "count", 1, 4))
    brief = write_brief(text, room, budget, count)
    concepts = brief.pop("concepts")[:count]
    run = {"id": uuid.uuid4().hex[:12], "text": text, "room": room, "width": width, "length": length, "brief": brief, "method": method}

    for concept in concepts:
        given = {p["role"]: p for p in concept["pieces"]}
        concept["pieces"] = [given.get(r) or {"role": r, "description": r.replace("_", " "), "color_hex": "#d8c8b0"}
                             for r in brief["roles"] + brief["generated"]]
        for piece in concept["pieces"]:
            piece["options"] = []
            if piece["role"] in generic.ROLES:
                continue
            products = eligible(piece, run)
            query = embed_text(f"product photo of a {piece['role'].replace('_', ' ')}: {piece['description']}")
            piece["options"] = [p["id"] for p in rank(query, products)[:OPTIONS]] if products else []

    def draw(concept: dict) -> Image.Image:
        parts = [{"text": "Real products from the store, a few options per furniture type:"}]
        for piece in concept["pieces"]:
            if piece["options"]:
                parts += [{"text": f"{piece['role'].replace('_', ' ')} options:"},
                          image_part(base.contact_sheet([PRODUCTS[i] for i in piece["options"]]))]
        window = room["openings"][1]
        free = "; ".join(f"{p['role'].replace('_', ' ')}: {p['description']}" for p in concept["pieces"] if p["role"] in generic.ROLES)
        parts.append({"text": f"""Photorealistic interior photograph of a {brief['purpose'].replace('_', ' ')}, {width / 1000} x {length / 1000} m, ceiling 2.7 m, with one {window['width_mm'] / 1000} m wide window.
Concept: {concept['name']}. {concept['atmosphere']}
For every furniture type above choose the ONE option that suits the concept and the other pieces best, and show exactly that product: same shape, colour and material as in its photo.
{f"Design these pieces freely in the same style, simple and compact: {free}." if free else ""}
{f"Arrangement: {brief['layout']}" if brief["layout"] else ""}
{"Keep the middle of the room empty." if brief["centre_clear"] else ""}
Use no other furniture. Create the beauty with composition, wall colour, textiles, light and decor.
Eye level, wide view of the whole room, every furniture piece fully visible. No people, no text, no numbers."""})
        return base.make_image(parts)

    if method == "image":
        with ThreadPoolExecutor(4) as pool:
            images = list(pool.map(draw, concepts))
        for i, image in enumerate(images):
            base.write(RUNS / run["id"] / f"concept{i}.jpg", base.to_jpeg(image))
    run["concepts"] = concepts
    save(RUNS / run["id"] / "run.json", run)
    return public(run)


def public(run: dict) -> dict:
    return {k: run[k] for k in ("id", "text", "room", "brief")} | {
        "method": run.get("method", "image"),
        "concepts": [{"name": c["name"], "summary": c["summary"]} for c in run["concepts"]]}


# --- Step 2: score real products ------------------------------------------------------


HEX = {"type": "STRING", "description": "#rrggbb"}
LOOK = obj(wall_hex=HEX, floor_hex=HEX, rug_hex=HEX, curtain_hex=HEX, accent_hex=HEX,
           rug=BOOLEAN, curtains=BOOLEAN, plant=BOOLEAN, floor_lamp=BOOLEAN, wall_art=BOOLEAN)


def read_concept(image: Image.Image, roles: list[str]) -> dict:
    return base.ask_json([image_part(image), {"text": """Describe this interior so it can be rebuilt with real products in 3D.
- "items": one entry per furniture role that is visible. "box_2d" is [ymin, xmin, ymax, xmax], 0-1000, tight around one piece. "color_hex" is the piece's own colour, corrected for lighting.
- "look": colours of the surfaces corrected for lighting, and which decor is present."""}], obj(
        items=arr(obj(role=enum(roles), description=STRING, color_hex=HEX, box_2d=arr(INTEGER))),
        look=LOOK,
        extras=arr(STRING),
    ))


def judge(concept: list[dict], piece: dict, products: list[dict]) -> list[dict]:
    """Scores of the products; concept is what they should suit, as a picture or as text."""
    result = base.ask_json([
        *concept,
        {"text": f"Numbered candidates for the {piece['role'].replace('_', ' ')} (wanted: {piece['description']}):"},
        image_part(base.contact_sheet(products)),
        {"text": """You are a strict interior designer. Score every numbered candidate from 0 to 10: if it replaced this piece in the concept room, how good would the room look? Consider style, shape, material and colour next to the other pieces. Use the full scale: 5 acceptable, 8 a designer would choose it, 10 the same product. "reason" is one short plain sentence in English that describes the product in this room, without mentioning numbers or candidates. "color_hex" is the main colour of the product (#rrggbb)."""},
    ], obj(scores=arr(obj(number=INTEGER, score=NUMBER, reason=STRING, color_hex=STRING))))
    scores = {s["number"]: s for s in result["scores"]}
    return [{"id": p["id"], "score": min(10, max(0, scores[i]["score"])), "reason": scores[i]["reason"],
             "color": scores[i]["color_hex"] if base.rgb(scores[i]["color_hex"]) else measured_color(p)}
            for i, p in enumerate(products) if i in scores]


def shortlist(ranked: list[dict], piece: dict) -> list[dict]:
    """What the vision model scores: the options of the brief, a few cheap ones so a set within the budget exists,
    then the closest."""
    first = [PRODUCTS[i] for i in piece["options"]] + sorted(ranked, key=lambda p: p["price_kzt"])[:3]
    chosen = {p["id"]: p for p in first}
    for p in ranked:
        if len(chosen) >= JUDGED:
            break
        chosen.setdefault(p["id"], p)
    return list(chosen.values())


def clean_look(look: dict) -> dict:
    return {k: v if not k.endswith("_hex") or base.rgb(v) else "#e8e2d8" for k, v in look.items()}


def match(run: dict, concept: int, path: Path, method: str) -> dict:
    """Taste scores of real products for the concept; computed once per concept and method."""
    file = path / f"match{concept}{'' if method == 'image' else '-' + method}.json"
    if not (found := load(file)):
        found = {"image": match_image, "text": match_text, "sets": match_sets}[method](run, concept, path)
        save(file, found)
    return found


def match_text(run: dict, concept: int, path: Path) -> dict:
    """Without a picture: every product is scored on its own against the words of the brief."""
    plan = run["concepts"][concept]
    pieces = [p for p in plan["pieces"] if p["role"] in ROLES]
    words = "\n".join(f"- {p['role'].replace('_', ' ')}: {p['description']}" for p in plan["pieces"])
    described = [{"text": f"""Client's wishes: {json.dumps(run["text"], ensure_ascii=False)}
Concept of the room: {plan["name"]}. {plan["atmosphere"]}
Furniture of the concept:
{words}"""}]

    def score(piece: dict) -> list[dict]:
        products = eligible(piece, run)
        if not products:
            return []
        query = embed_text(f"product photo of a {piece['role'].replace('_', ' ')}: {piece['description']}")
        return judge(described, piece, shortlist(rank(query, products), piece))

    with ThreadPoolExecutor(4) as pool:
        look = pool.submit(base.ask_json, [*described, {"text": "Choose the colours of the surfaces and the decor for this room. \"extras\": at most five small decor items, in English."}],
                           obj(look=LOOK, extras=arr(STRING)))
        lists = list(pool.map(score, pieces))
        look = look.result()
    return {"look": clean_look(look["look"]), "extras": look["extras"],
            "roles": {p["role"]: sorted(scored, key=lambda s: -s["score"]) for p, scored in zip(pieces, lists)},
            "generated": {p["role"]: p["color_hex"] if base.rgb(p["color_hex"]) else "#d8d2c6"
                          for p in plan["pieces"] if p["role"] in generic.ROLES}}


def anchored(matched: dict, anchor: dict) -> dict:
    """The same scores, moved towards products whose photos are close to the anchor's."""
    result = matched | {"roles": {}}
    vectors = base.product_vectors([PRODUCTS[s["id"]] for scored in matched["roles"].values() for s in scored])
    for role, scored in matched["roles"].items():
        # Photos of different furniture types are far apart, so only the order within a role counts.
        order = sorted(scored, key=lambda s: -base.cosine(vectors[anchor["id"]], vectors[s["id"]]))
        near = {s["id"]: 10 * (1 - i / len(order)) for i, s in enumerate(order)}
        near[anchor["id"]] = 20  # the anchor itself always wins its role
        result["roles"][role] = sorted((s | {"score": min(10, (s["score"] + near[s["id"]]) / 2)} for s in scored), key=lambda s: -s["score"])
    return result


def match_sets(run: dict, concept: int, path: Path) -> dict:
    """Without a picture: the solver builds several affordable sets around different main pieces,
    then the vision model compares whole sets by the photos of their products."""
    matched = match(run, concept, path, "text")
    main = sorted((r for r, scored in matched["roles"].items() if scored), key=lambda r: -SHARE[r])[:2]
    anchors = [s for r, count in zip(main, (3, 2)) for s in matched["roles"][r][:count]]

    sets: dict[frozenset, list[dict]] = {}
    for variant in [matched, *(anchored(matched, a) for a in anchors)]:
        try:
            proposals, _ = propose(run, variant, run["brief"]["budget_kzt"], [], [], set())
        except UserError:
            continue
        items = [n for n in proposals[0]["nodes"] if n["role"] in ROLES]
        sets.setdefault(frozenset(n["product"] for n in items), items)
    if not sets:
        return matched
    # Not in the order they were built, because models tend to favour the first options.
    options = sorted(sets, key=lambda s: hashlib.sha256("".join(sorted(s)).encode()).hexdigest())
    best = options[0]
    if len(options) > 1:
        parts = [{"text": f"Client's wishes: {json.dumps(run['text'], ensure_ascii=False)}\nEach set below is all the furniture of one room, real product photos."}]
        for i, option in enumerate(options):
            parts += [{"text": f"Set {i}:"}, image_part(base.contact_sheet(sorted((PRODUCTS[p] for p in option), key=lambda p: -SHARE[p["role"]])))]
        parts.append({"text": """You are a strict interior designer. Compare the sets as whole rooms: do the pieces belong together in style, wood tone, colour, shape and weight, and does the set suit the client's wishes? One clashing piece spoils a set. Missing furniture that the client needs is a fault. Score every set from 0 to 10, with different scores for different quality."""})
        scores = base.ask_json(parts, obj(sets=arr(obj(number=INTEGER, reason=STRING, score=NUMBER))))["sets"]
        points = {s["number"]: s["score"] for s in scores}
        best = options[max(range(len(options)), key=lambda i: points.get(i, -1))]
    # The winners lead their roles; the others stay available for swaps and later changes.
    return matched | {"roles": {
        role: sorted((s | {"score": 10 if s["id"] in best else round(s["score"] * 0.7, 1)} for s in scored), key=lambda s: -s["score"])
        for role, scored in matched["roles"].items()}}


def match_image(run: dict, concept: int, path: Path) -> dict:
    """By likeness to the generated picture of the concept."""
    image = Image.open(path / f"concept{concept}.jpg").convert("RGB")
    generated = run["brief"]["generated"]
    seen = read_concept(image, run["brief"]["roles"] + generated)
    visible = {}
    for item in seen["items"]:
        visible.setdefault(item["role"], item)

    def candidates(piece: dict) -> list[dict]:
        item = visible.get(piece["role"])
        products = eligible(piece | ({"color_hex": item["color_hex"]} if item else {}), run)
        known = {p["id"] for p in products}
        products += [PRODUCTS[i] for i in piece["options"] if i not in known]
        if not products:
            return []
        query = (base.embed([base.crop(image, item["box_2d"])])[0] if item else embed_text(piece["description"]))
        return judge([{"text": "Concept image:"}, image_part(image)], item or piece, shortlist(rank(query, products), piece))

    pieces = [p for p in run["concepts"][concept]["pieces"] if p["role"] in ROLES]
    with ThreadPoolExecutor(3) as pool:
        lists = list(pool.map(candidates, pieces))
    result = {"look": clean_look(seen["look"]),
              "extras": seen["extras"], "roles": {}, "generated": {}}
    for piece in run["concepts"][concept]["pieces"]:
        if piece["role"] in generated:
            color = visible.get(piece["role"], piece)["color_hex"]
            result["generated"][piece["role"]] = color if base.rgb(color) else "#d8d2c6"
    for piece, scored in zip(pieces, lists):
        result["roles"][piece["role"]] = sorted(scored, key=lambda s: -s["score"])
    return result


# --- Step 3: solver -------------------------------------------------------------


def run_solver(*args: str) -> str:
    done = subprocess.run([SOLVER, *args], capture_output=True, text=True, timeout=120)
    if done.returncode:
        message = done.stderr.strip().splitlines()[-1] if done.stderr.strip() else "unknown error"
        if "fixed nodes already break rule" in message:
            raise UserError("The kept items break a placement rule. Fix the red items or unlock them, then try again.")
        raise UserError(f"The layout solver failed: {message}")
    return done.stdout


def solver_purpose(brief: dict, roles: list[str]) -> str:
    """The furniture program closest to a combined room."""
    if brief["purpose"] in CORE:
        return brief["purpose"]
    return "bedroom" if "bed" in roles else "office" if "desk" in roles and "sofa" not in roles else "living_room"


def solve(run: dict, matched: dict, tier: str, require: list[str], roles: list[str], keep: list[dict], budget: int,
          obstacles: list[dict]) -> dict:
    taste, products = {}, []
    kept = {n["product"] for n in keep}
    for role, scored in matched["roles"].items():
        floor = {"best": scored[0]["score"] - 1.5 if scored else 0, "good": GOOD, "any": 0}[tier]
        use = [s for s in scored if s["score"] >= floor] or scored
        for s in scored:
            if s in use or s["id"] in kept:
                taste[s["id"]] = 1.0 if s["id"] in kept else s["score"] / 10
                products.append(PRODUCTS[s["id"]] | {"color_hex": s["color"]})
    brief = {k: run["brief"][k] for k in ("occupants", "activities")} | {
        "purpose": solver_purpose(run["brief"], roles), "near": {r: p for r, p in run["brief"]["near"].items() if r in roles},
        "budget_kzt": budget, "require": require, "exclude": [r for r in ROLES if r not in roles], "limit": LIMIT}
    with tempfile.TemporaryDirectory() as directory:
        tmp = Path(directory)
        save(tmp / "catalog.json", products)
        save(tmp / "taste.json", taste)
        save(tmp / "request.json", {"room": run["room"] | {"obstacles": obstacles}, "brief": brief, "k": 3, "fixed": keep})
        run_solver("-catalog", str(tmp / "catalog.json"), "-taste", str(tmp / "taste.json"),
                   "-request", str(tmp / "request.json"), "-out", str(tmp / "out.json"))
        return json.loads((tmp / "out.json").read_text())


def clean_nodes(nodes: object) -> list[dict]:
    """Nodes sent by the page, rebuilt from catalogue data so sizes and types cannot be wrong."""
    if not isinstance(nodes, list) or len(nodes) > 40:
        raise UserError("Invalid furniture list.")
    result = []
    for n in nodes:
        try:
            product = generic.product(n["product"]) or PRODUCTS[n["product"]]
            pose = {k: int(n["pose"][k]) for k in ("x_mm", "z_mm", "rot_deg")}
            result.append({"id": str(n["id"]), "slot": str(n["slot"]), "role": product["role"], "product": product["id"], "generic": "generic" in product,
                           "types": [product["type"]], "dims_mm": product["dims_mm"], "bottom_mm": product.get("bottom_mm", 0),
                           "attach": {"kind": "free"} | pose, "pose": pose})
        except (KeyError, TypeError, ValueError):
            raise UserError("Invalid furniture item.") from None
    return result


def tv_misaligned(nodes: list[dict]) -> int:
    """1 when the TV is not straight in front of the sofa: people notice this more than the solver's score does."""
    pose = {n["role"]: n["pose"] for n in nodes}
    if "sofa" not in pose or "tv_stand" not in pose:
        return 0
    sofa, tv = pose["sofa"], pose["tv_stand"]
    angle = math.radians(sofa["rot_deg"])
    dx, dz = tv["x_mm"] - sofa["x_mm"], tv["z_mm"] - sofa["z_mm"]
    ahead, aside = dx * math.sin(angle) + dz * math.cos(angle), dx * math.cos(angle) - dz * math.sin(angle)
    return int(ahead <= 0 or abs(aside) > 500)


def wish_distance(run: dict, nodes: list[dict]) -> float:
    """Mean distance in metres between the items and the places the client asked for."""
    near = run["brief"]["near"]
    distances = [math.dist((n["pose"]["x_mm"], n["pose"]["z_mm"]), near[n["role"]]) / 1000 for n in nodes if n["role"] in near]
    return sum(distances) / len(distances) if distances else 0


def movable(proposal: dict) -> list[dict]:
    """The items that make a design different: store products, or the generated ones when there are no others."""
    return [n for n in proposal["nodes"] if n["role"] in ROLES] or proposal["nodes"]


def different(proposals: list[dict]) -> list[dict]:
    """Drops designs whose store products stand within 30 cm of those of a better design."""
    chosen: list[dict] = []
    for p in proposals:
        def same(other: dict) -> bool:
            a, b = ({(n["role"], i): n for i, n in enumerate(sorted(movable(q), key=lambda n: (n["role"], n["id"])))} for q in (p, other))
            return a.keys() == b.keys() and all(
                a[k]["product"] == b[k]["product"] and a[k]["pose"]["rot_deg"] == b[k]["pose"]["rot_deg"]
                and math.dist((a[k]["pose"]["x_mm"], a[k]["pose"]["z_mm"]), (b[k]["pose"]["x_mm"], b[k]["pose"]["z_mm"])) < 300 for k in a)
        if not any(same(other) for other in chosen):
            chosen.append(p)
    return chosen


def body_rect(node: dict) -> generic.Rect:
    w, d, _ = node["dims_mm"]
    if node["pose"]["rot_deg"] % 180:
        w, d = d, w
    x, z = node["pose"]["x_mm"], node["pose"]["z_mm"]
    return x - w // 2, z - d // 2, x + w // 2, z + d // 2


def make_design(body: dict) -> dict:
    path = folder(body.get("run"))
    run = load(path / "run.json")
    run["brief"] = {"generated": [], "near": {}, "centre_clear": False} | run["brief"]  # runs from before studios
    concept = concept_number(body, run)
    method = chosen_method(body.get("method", run.get("method", "image")))
    budget = int(base.number(body, "budget", 50_000, 100_000_000)) if "budget" in body else run["brief"]["budget_kzt"]
    keep = clean_nodes(body.get("keep", []))
    keep_generic = [n for n in keep if n.pop("generic")]
    keep = [n for n in keep if n not in keep_generic]
    for node in keep_generic:
        node["id"] = f"{node['role']}#keep"
    for i, node in enumerate(keep):
        node["id"] = f"{node['slot']}#keep{i}"
    removed = {r for r in body.get("removed", []) if r in ALL_ROLES} - {n["role"] for n in keep + keep_generic}
    matched = match(run, concept, path, method)
    proposals, notes = propose(run, matched, budget, keep, keep_generic, removed)
    used = {n["product"] for p in proposals for n in p["nodes"]}
    products = {}
    for scored in matched["roles"].values():
        for s in scored:
            p = PRODUCTS[s["id"]]
            products[p["id"]] = {k: p.get(k) for k in ("id", "name", "url", "role", "type", "dims_mm", "price_kzt")} | {
                "bottom_mm": p.get("bottom_mm", 0), "color": s["color"], "score": s["score"], "reason": s["reason"]}
    for product_id in used - set(products):
        if piece := generic.product(product_id):
            products[product_id] = piece | {"color": matched.get("generated", {}).get(piece["role"], piece["color"])}
            continue
        # a kept product from an earlier swap
        p = PRODUCTS[product_id]
        products[product_id] = {k: p.get(k) for k in ("id", "name", "url", "role", "type", "dims_mm", "price_kzt")} | {
            "bottom_mm": p.get("bottom_mm", 0), "color": measured_color(p), "score": None, "reason": ""}
    available = {r for r, scored in matched["roles"].items() if scored}
    result = {"concept": concept, "method": method, "budget": budget, "look": matched["look"], "extras": matched["extras"],
              "notes": notes, "missing": [r for r in run["brief"]["roles"] if r not in available],
              "products": products, "proposals": proposals, "active": 0, "locked": []}
    save(design_file(path, concept, method), result)
    return result


def propose(run: dict, matched: dict, budget: int, keep: list[dict], keep_generic: list[dict], removed: set[str]) -> tuple[list[dict], list[str]]:
    """Up to three solved layouts, best first, and notes for the client."""
    available = {r for r, scored in matched["roles"].items() if scored}
    roles = [r for r in run["brief"]["roles"] if r in available and r not in removed]
    roles = [r for r in roles if NEEDS.get(r, r) in roles]
    must = [r for r in run["brief"]["must_have"] if r in roles]
    kept_roles = [n["role"] for n in keep]
    # From the full concept with the best matches to the minimum room with any product.
    attempts = [("best", roles), ("good", roles), ("best", must), ("good", must), ("any", roles), ("any", must), ("any", [])]
    generated = [r for r in run["brief"]["generated"] if r not in removed]
    if not roles and not generated:
        raise UserError("Nothing is left to arrange.")
    centre_clear = run["brief"]["centre_clear"]
    blocked = [body_rect(n) for n in keep]
    found_designs, best_level, used_centre, reasons = [], len(attempts), 0, ""
    for centre in (0.4, 0.25, 0) if centre_clear else (0,):
        # A smaller empty middle is worth it only for a better level of products; none at all is the last resort.
        if found_designs and not centre:
            break
        limit = best_level if found_designs else len(attempts)
        arrangements = generic.arrange(run["room"], generated, run["brief"]["near"], run["brief"]["occupants"], centre,
                                       keep_generic, blocked, 4) if generated else [[]]
        for pieces in arrangements:
            obstacles = generic.obstacles(pieces, run["room"], centre)
            if not roles:
                used_centre = centre
                found_designs.append((pieces, {"points": 90, "graph": {"nodes": []}, "facts": []}))
                continue
            for level, (tier, require) in enumerate(attempts[:limit]):
                found = solve(run, matched, tier, list(dict.fromkeys(require + kept_roles)), roles, keep, budget, obstacles)
                valid = [p for p in found["proposals"] if p["complete"] and not violations_of(run, p["graph"]["nodes"] + pieces)]
                if valid:
                    if level < best_level:
                        found_designs, best_level, used_centre = [], level, centre
                        limit = level + 1
                    found_designs += [(pieces, p) for p in valid]
                    break
                reasons = " ".join(d["text"] for d in found.get("diagnostics", [])) or reasons
    if not found_designs:
        raise UserError(f"No valid layout exists for this room and budget. {reasons}")
    notes = ["The middle of the room could not stay fully empty."] if centre_clear and not used_centre else []

    scores = {s["id"]: s["score"] for scored in matched["roles"].values() for s in scored}
    proposals = []
    for pieces, p in found_designs:
        nodes = [{k: n.get(k) for k in ("id", "slot", "role", "product", "pose")} for n in p["graph"]["nodes"]]
        nodes += [{k: n[k] for k in ("id", "slot", "role", "product", "pose")} for n in pieces]
        facts: dict[str, list[str]] = {}
        for f in p["facts"]:
            if f.get("node") and f["kind"] in ("placement", "relation"):
                facts.setdefault(f["node"], []).append(f["text"])
        for n in nodes:
            n["why"] = " ".join(facts.get(n["id"], []))
        real = [n for n in nodes if n["role"] in SHARE]
        taste = sum(SHARE[n["role"]] * scores.get(n["product"], 0) for n in real) / (sum(SHARE[n["role"]] for n in real) or 1)
        proposals.append({"rank": p["points"] / 10 + taste - tv_misaligned(nodes) - 2 * wish_distance(run, nodes), "nodes": nodes,
                          "left_out": [r for r in roles + generated if r not in {n["role"] for n in nodes}]})
    proposals.sort(key=lambda p: -p["rank"])  # layout quality and taste count equally, then the wished places
    return different(proposals)[:3], notes


def violations_of(run: dict, nodes: list[dict]) -> list[dict]:
    """The hard rules for all items, generated ones included."""
    bodies = clean_nodes(nodes)
    for n in bodies:
        if n.pop("generic"):
            n["product"] = ""
    with tempfile.TemporaryDirectory() as directory:
        path = Path(directory) / "design.json"
        save(path, {"room": run["room"], "nodes": bodies})
        return json.loads(run_solver("-check", str(path)))


def check(body: dict) -> dict:
    run = load(folder(body.get("run")) / "run.json")
    return {"violations": violations_of(run, body.get("nodes"))}


# --- Step 4: realistic picture ------------------------------------------------------


def picture(body: dict) -> dict:
    path = folder(body.get("run"))
    run = load(path / "run.json")
    concept = concept_number(body, run)
    nodes = clean_nodes(body.get("nodes"))
    try:
        data = str(body.get("snapshot", "")).partition("base64,")[2]
        snapshot = Image.open(io.BytesIO(base64.b64decode(data, validate=True))).convert("RGB")
    except (OSError, ValueError, binascii.Error):
        raise UserError("The 3D view could not be captured.") from None
    parts = [{"text": "Image 1: 3D model of the room. It defines the camera, the walls, the openings and the exact place and size of every item."},
             image_part(snapshot)]
    if (path / f"concept{concept}.jpg").exists():
        style = "image 2"
        parts += [{"text": "Image 2: concept. It defines the mood, wall colour, textiles, light and decor."},
                  image_part(Image.open(path / f"concept{concept}.jpg"))]
    else:
        plan = run["concepts"][concept]
        style = "the concept text"
        parts.append({"text": f"Concept text, it defines the mood, textiles, light and decor: {plan['name']}. {plan['atmosphere']}"})
    for product_id, count in Counter(n["product"] for n in nodes).items():
        product = PRODUCTS.get(product_id)
        if not product:
            parts.append({"text": f"The {generic.product(product_id)['name'].lower()} has no product photo: take its place and size from image 1 and its style from {style}."})
        elif photo := base.photo(product):
            w, d, h = product["dims_mm"]
            parts += [{"text": f"Real {product['role'].replace('_', ' ')}, {count} in the room, {w} x {d} x {h} mm:"}, image_part(photo)]
    parts.append({"text": f"""Turn image 1 into a photorealistic interior photograph. Keep its camera, room and furniture arrangement exactly. Each simplified 3D item becomes the matching real product from the photos, with its true shape, colour and material. Take mood, light, textiles and small decor from {style}. Add or remove no furniture. No people, no text."""})
    name = f"picture{concept}.jpg"
    base.write(path / name, base.to_jpeg(base.make_image(parts)))
    return {"image": f"/files/{run['id']}/{name}?t={int(time.time())}"}


# --- HTTP ----------------------------------------------------------------------------


def concept_number(body: dict, run: dict) -> int:
    concept = int(base.number(body, "concept", 0, 3))
    if concept >= len(run["concepts"]):
        raise UserError("Unknown concept.")
    return concept


def save_design(body: dict) -> dict:
    path = folder(body.get("run"))
    concept = concept_number(body, load(path / "run.json"))
    design = body.get("design")
    if not isinstance(design, dict) or not design.get("proposals"):
        raise UserError("Nothing to save.")
    for proposal in design["proposals"]:
        clean_nodes(proposal.get("nodes"))
    save(design_file(path, concept, chosen_method(design.get("method", "image"))), design)
    return {}


ACTIONS = {"/api/concepts": make_concepts, "/api/design": make_design, "/api/check": check,
           "/api/picture": picture, "/api/save": save_design}


class Handler(base.Handler):
    def do_GET(self) -> None:
        path = self.path.partition("?")[0]
        kind = "text/javascript; charset=utf-8"
        if path in ("/", "/ui.js", "/scene.js"):
            file = HERE / (path[1:] or "index.html")
            kind = kind if path != "/" else "text/html; charset=utf-8"
        elif path == "/three/three.module.js":
            file = THREE / "build/three.module.min.js"
        elif found := re.fullmatch(r"/three/addons/((?:\w+/)+\w+\.js)", path):
            file = THREE / "examples/jsm" / found[1]
        elif found := re.fullmatch(r"/files/([0-9a-f]{12})/((?:concept|picture)\d\.jpg)", path):
            file, kind = RUNS / found[1] / found[2], "image/jpeg"
        elif found := re.fullmatch(r"/photo/([\w-]+)", path):
            file, kind = base.PHOTOS / f"{found[1]}.jpg", "image/jpeg"
        elif found := re.fullmatch(r"/api/run/([0-9a-f]{12})/(\d)(?:/(text|image|sets))?", path):
            run = load(RUNS / found[1] / "run.json")
            if not run:
                return self.reply(404, "application/json", b"{}")
            design = load(design_file(RUNS / found[1], int(found[2]), found[3] or run.get("method", "image")))
            return self.reply(200, "application/json", json.dumps({"run": public(run), "design": design}, ensure_ascii=False).encode())
        else:
            return self.reply(404, "text/plain", b"Not found")
        if not file.is_file():
            return self.reply(404, "text/plain", b"Not found")
        self.reply(200, kind, file.read_bytes())

    def do_POST(self) -> None:
        # A JSON content type keeps other websites from spending the API key through this server.
        if self.headers.get_content_type() != "application/json":
            return self.reply(415, "application/json", b'{"error": "JSON only"}')
        try:
            body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))))
            if not isinstance(body, dict) or self.path not in ACTIONS:
                raise UserError("Invalid request.")
            status, result = 200, ACTIONS[self.path](body)
        except UserError as error:
            status, result = 400, {"error": str(error)}
        except Exception as error:
            traceback.print_exc()
            status, result = 500, {"error": f"Unexpected {type(error).__name__}, see the server log."}
        self.reply(status, "application/json", json.dumps(result, ensure_ascii=False).encode())

    def log_message(self, *args: object) -> None:
        if self.command == "POST":
            super().log_message(*args)


def build_solver() -> None:
    SOLVER.parent.mkdir(parents=True, exist_ok=True)
    try:
        subprocess.run(["go", "build", "-o", SOLVER, "./cmd/designer"], cwd=ROOT / "core", check=True)
    except (OSError, subprocess.CalledProcessError):
        sys.exit("Could not build the layout solver. Install Go, then check `go build ./...` in core/.")
    if not THREE.is_dir():
        sys.exit("three.js is missing. Run `npm install` in frontend/ first.")


if __name__ == "__main__":
    build_solver()
    port = int(os.environ.get("DESIGNER_PORT", "8020"))
    if not os.environ.get("GEMINI_API_KEY"):
        print("Warning: GEMINI_API_KEY is not set. Add it to .env in the project root.")
    print(f"Designer: http://localhost:{port}", flush=True)
    ThreadingHTTPServer(("127.0.0.1", port), Handler).serve_forever()
