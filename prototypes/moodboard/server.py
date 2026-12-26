# /// script
# requires-python = ">=3.12"
# dependencies = ["pillow>=11"]
# ///
"""Moodboard prototype: wishes -> concept images -> real catalogue products.

Run from anywhere: uv run prototypes/moodboard/server.py
Throwaway experiment, see README.md.
"""

import base64
import io
import json
import math
import os
import re
import threading
import time
import traceback
import urllib.error
import urllib.request
import uuid
from concurrent.futures import ThreadPoolExecutor
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from statistics import quantiles

from PIL import Image, ImageDraw

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent.parent
CATALOG = ROOT / "pipeline/data/mebel_kz.enriched.json"
CACHE = HERE / ".cache"
RUNS, PHOTOS, EMBEDDINGS = CACHE / "runs", CACHE / "photos", CACHE / "embeddings"
API = "https://generativelanguage.googleapis.com/v1beta/models/"

PREFILTER = 60  # products per role whose photos are embedded
SHORTLIST = 8  # products per role shown to the vision model
MAX_ROLES = 7


def load_env() -> None:
    path = ROOT / ".env"
    if path.exists():
        for line in path.read_text().splitlines():
            key, sep, value = line.partition("=")
            if sep and not key.strip().startswith("#"):
                os.environ.setdefault(key.strip(), value.strip().strip("\"'"))


load_env()
TEXT_MODEL = os.environ.get("GEMINI_TEXT_MODEL", "gemini-3.8-flash")
IMAGE_MODEL = os.environ.get("GEMINI_IMAGE_MODEL", "gemini-nano-banana-2.1")
EMBED_MODEL = os.environ.get("GEMINI_EMBED_MODEL", "gemini-embedding-2")


class UserError(Exception):
    """An error whose message is safe and useful to show in the page."""


# --- Gemini -----------------------------------------------------------------


def gemini(model: str, method: str, body: dict) -> dict:
    key = os.environ.get("GEMINI_API_KEY")
    if not key:
        raise UserError("GEMINI_API_KEY is not set. Add it to .env in the project root and restart the server.")
    request = urllib.request.Request(
        f"{API}{model}:{method}",
        data=json.dumps(body).encode(),
        headers={"Content-Type": "application/json", "x-goog-api-key": key},
    )
    for attempt in range(3):
        try:
            with urllib.request.urlopen(request, timeout=180) as response:
                return json.load(response)
        except urllib.error.HTTPError as error:
            text = error.read().decode(errors="replace")
            if error.code in (429, 500, 503) and attempt < 2:
                time.sleep(4 * (attempt + 1))
                continue
            try:
                text = json.loads(text)["error"]["message"]
            except (ValueError, KeyError, TypeError):
                pass
            raise UserError(f"Gemini {model} returned {error.code}: {text[:400]}") from None
        except (urllib.error.URLError, TimeoutError) as error:
            raise UserError(f"Could not reach Gemini ({model}): {error}") from None
    raise AssertionError("unreachable")


def image_part(image: Image.Image) -> dict:
    return {"inlineData": {"mimeType": "image/jpeg", "data": base64.b64encode(to_jpeg(image)).decode()}}


def to_jpeg(image: Image.Image) -> bytes:
    out = io.BytesIO()
    image.convert("RGB").save(out, "JPEG", quality=88)
    return out.getvalue()


def answer_parts(response: dict) -> list[dict]:
    candidates = response.get("candidates") or []
    if not candidates:
        raise UserError(f"Gemini blocked the request: {response.get('promptFeedback')}")
    parts = [p for p in candidates[0].get("content", {}).get("parts", []) if not p.get("thought")]
    if not parts:
        raise UserError(f"Gemini returned nothing (finish reason: {candidates[0].get('finishReason')})")
    return parts


def ask_json(parts: list[dict], schema: dict) -> dict:
    response = gemini(TEXT_MODEL, "generateContent", {
        "contents": [{"role": "user", "parts": parts}],
        "generationConfig": {"responseMimeType": "application/json", "responseSchema": schema},
    })
    text = "".join(p.get("text", "") for p in answer_parts(response))
    try:
        return json.loads(text)
    except ValueError:
        raise UserError("Gemini returned incomplete JSON. Please try again.") from None


def make_image(parts: list[dict]) -> Image.Image:
    response = gemini(IMAGE_MODEL, "generateContent", {
        "contents": [{"role": "user", "parts": parts}],
        "generationConfig": {"responseModalities": ["TEXT", "IMAGE"], "imageConfig": {"aspectRatio": "4:3"}},
    })
    for part in answer_parts(response):
        if "inlineData" in part:
            return Image.open(io.BytesIO(base64.b64decode(part["inlineData"]["data"]))).convert("RGB")
    raise UserError("The image model answered without an image. Try rewording the request.")


def embed(images: list[Image.Image]) -> list[list[float]]:
    response = gemini(EMBED_MODEL, "batchEmbedContents", {"requests": [
        {"model": f"models/{EMBED_MODEL}", "content": {"parts": [image_part(i)]}, "outputDimensionality": 768}
        for i in images
    ]})
    return [e["values"] for e in response["embeddings"]]


# --- Catalogue --------------------------------------------------------------

PRODUCTS = {p["id"]: p for p in json.loads(CATALOG.read_text()) if p.get("role") and p.get("image_urls")}
ROLES = sorted({p["role"] for p in PRODUCTS.values()})


def rgb(value: str | None) -> tuple[int, int, int] | None:
    match = re.fullmatch(r"#?([0-9a-fA-F]{6})", value or "")
    return tuple(int(match[1][i : i + 2], 16) for i in (0, 2, 4)) if match else None


def color_distance(a: str | None, b: str | None) -> float:
    x, y = rgb(a), rgb(b)
    return math.dist(x, y) / 441.7 if x and y else 0.5


def price_guide() -> str:
    lines = []
    for role in ROLES:
        low, mid, high = quantiles([p["price_kzt"] for p in PRODUCTS.values() if p["role"] == role], n=4)
        lines.append(f"{role}: cheap {low:.0f}, typical {mid:.0f}, expensive {high:.0f}")
    return "\n".join(lines)


def prefilter(item: dict, room: dict) -> list[dict]:
    """Products that fit the room and budget: best colour variant per family, closest colours first."""
    long_wall, short_wall = max(room["width"], room["length"]) * 1000, min(room["width"], room["length"]) * 1000
    families: dict[str, tuple[float, dict]] = {}
    for p in PRODUCTS.values():
        if p["role"] != item["role"] or p["price_kzt"] * item["quantity"] > room["budget"]:
            continue
        w, d = p["dims_mm"][:2]
        if max(w, d) > long_wall or min(w, d) > short_wall or w * d > 0.25 * long_wall * short_wall:
            continue
        # Kids' furniture shares roles with adult furniture; keep it out unless asked for.
        if (".kids" in p["type"] or ".bunk" in p["type"]) and not room["for_child"]:
            continue
        distance = color_distance(item["color_hex"], p.get("color_hex"))
        if p["family_id"] not in families or distance < families[p["family_id"]][0]:
            families[p["family_id"]] = (distance, p)
    ranked = [p for _, p in sorted(families.values(), key=lambda t: (t[0], t[1]["id"]))]
    # Reserve a third for the cheapest ones so that a set within budget can exist.
    head = ranked[: PREFILTER * 2 // 3]
    rest = sorted(ranked[len(head):], key=lambda p: p["price_kzt"])
    return head + rest[: PREFILTER - len(head)]


def photo(product: dict) -> Image.Image | None:
    path = PHOTOS / f"{product['id']}.jpg"
    if not path.exists():
        request = urllib.request.Request(product["image_urls"][0], headers={"User-Agent": "Mozilla/5.0"})
        try:
            with urllib.request.urlopen(request, timeout=20) as response:
                image = Image.open(io.BytesIO(response.read())).convert("RGB")
        except (OSError, ValueError):
            return None
        image.thumbnail((448, 448))
        write(path, to_jpeg(image))
    return Image.open(path).convert("RGB")


def write(path: Path, data: bytes) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_name(f"{path.name}.{uuid.uuid4().hex}.tmp")
    temporary.write_bytes(data)
    temporary.replace(path)


def product_vectors(products: list[dict]) -> dict[str, list[float]]:
    folder = EMBEDDINGS / EMBED_MODEL
    vectors, missing = {}, []
    for p in products:
        path = folder / f"{p['id']}.json"
        if path.exists():
            vectors[p["id"]] = json.loads(path.read_text())
        else:
            missing.append(p)
    with ThreadPoolExecutor(8) as pool:
        loaded = [(p, image) for p, image in zip(missing, pool.map(photo, missing)) if image]
    if missing and not loaded and not vectors:
        raise UserError("Could not download any product photos from the store.")
    chunks = [loaded[i : i + 20] for i in range(0, len(loaded), 20)]
    with ThreadPoolExecutor(3) as pool:
        for chunk, result in zip(chunks, pool.map(lambda c: embed([image for _, image in c]), chunks)):
            for (p, _), vector in zip(chunk, result):
                write(folder / f"{p['id']}.json", json.dumps(vector).encode())
                vectors[p["id"]] = vector
    return vectors


def cosine(a: list[float], b: list[float]) -> float:
    return sum(x * y for x, y in zip(a, b)) / ((math.hypot(*a) * math.hypot(*b)) or 1)


# --- Step 1 and 2: brief and concepts ----------------------------------------

STRING, NUMBER, INTEGER = {"type": "STRING"}, {"type": "NUMBER"}, {"type": "INTEGER"}


def obj(**properties: dict) -> dict:
    return {"type": "OBJECT", "properties": properties, "required": list(properties)}


def arr(items: dict) -> dict:
    return {"type": "ARRAY", "items": items}


def make_concepts(text: str, width: float, length: float, budget: int, count: int) -> dict:
    brief = ask_json([{"text": f"""You are an interior designer. Turn the client's wishes into {count} clearly different concepts for one room.

Client's wishes: {json.dumps(text, ensure_ascii=False)}
Room: {width} x {length} m. Furniture budget: {budget} KZT.

Main furniture will be bought from a store that sells only these categories (prices in KZT):
{price_guide()}

Rules:
- Choose 3 to {MAX_ROLES} categories that this room needs and the budget allows. Show furniture that looks as expensive as the budget, not more.
- Respect practical needs (children, pets, work, storage).
- Each concept must differ in palette, materials and mood, not only in wording, while still matching the wishes.
- "prompt" is an English prompt for a photorealistic interior image: name every main furniture piece with shape, colour and material, then textiles, light and decor. Mention the real size of the room.
- "name" and "summary" use the language of the client's wishes.
- "for_child" is true only when the room is for a child."""}], obj(
        for_child={"type": "BOOLEAN"},
        concepts=arr(obj(name=STRING, summary=STRING, prompt=STRING)),
    ))
    concepts = brief["concepts"][:count]
    if not concepts:
        raise UserError("Gemini proposed no concepts. Please try again.")

    def draw(concept: dict) -> Image.Image:
        return make_image([{"text": concept["prompt"] + "\n\nPhotorealistic interior photograph, eye level, wide view of the whole "
                            "room, every main furniture piece fully visible and unobstructed. No people, no text."}])

    with ThreadPoolExecutor(4) as pool:
        images = list(pool.map(draw, concepts))
    run_id = uuid.uuid4().hex[:12]
    for i, image in enumerate(images):
        write(RUNS / run_id / f"concept{i}.jpg", to_jpeg(image))
    run = {"id": run_id, "text": text, "concepts": concepts,
           "room": {"width": width, "length": length, "budget": budget, "for_child": brief["for_child"]}}
    save_run(run)
    return run


def run_path(run_id: str) -> Path:
    if not re.fullmatch(r"[0-9a-f]{12}", str(run_id)):
        raise UserError("Unknown run")
    return RUNS / run_id / "run.json"


def load_run(run_id: str, concept: int) -> tuple[dict, Image.Image]:
    path = run_path(run_id)
    if not path.exists():
        raise UserError("Unknown run")
    run = json.loads(path.read_text())
    if not 0 <= concept < len(run["concepts"]):
        raise UserError("Unknown concept")
    return run, Image.open(path.parent / f"concept{concept}.jpg").convert("RGB")


def save_run(run: dict) -> None:
    write(run_path(run["id"]), json.dumps(run, ensure_ascii=False, indent=1).encode())


# --- Step 3: read the concept image ------------------------------------------


def read_concept(image: Image.Image) -> dict:
    seen = ask_json([image_part(image), {"text": f"""Describe the furniture in this interior image so that similar real products can be found.

- "items": the main furniture, one entry per distinct piece, most important first, at most {MAX_ROLES}. "role" must be one of the allowed values; use the closest one. Identical pieces are one entry with "quantity". Never list two entries with the same role.
- "box_2d" is [ymin, xmin, ymax, xmax], normalised to 0-1000, tight around one piece.
- "color_hex" is the main colour of the piece itself, corrected for lighting.
- "palette": 4 to 6 hex colours of the whole room.
- "extras": rugs, lamps, curtains, plants, art and other things that are not one of the roles."""}], obj(
        palette=arr(STRING),
        items=arr(obj(role={"type": "STRING", "enum": ROLES}, description=STRING, color_hex=STRING,
                      quantity=INTEGER, box_2d=arr(INTEGER))),
        extras=arr(STRING),
    ))
    items, used = [], set()
    for item in seen["items"]:
        if item["role"] in used or item["role"] not in ROLES or len(items) == MAX_ROLES:
            continue
        used.add(item["role"])
        item["quantity"] = min(4, max(1, item["quantity"]))
        items.append(item)
    if not items:
        raise UserError("No furniture was recognised in this concept.")
    seen["items"] = items
    seen["palette"] = [c for c in seen["palette"] if rgb(c)]
    return seen


def crop(image: Image.Image, box: list[int]) -> Image.Image:
    if len(box) != 4:
        return image
    y0, x0, y1, x1 = (min(1000, max(0, v)) for v in box)
    if x1 - x0 < 20 or y1 - y0 < 20:
        return image
    w, h = image.size
    return image.crop((x0 * w // 1000, y0 * h // 1000, x1 * w // 1000, y1 * h // 1000))


# --- Step 4 and 5: find products and choose the set ----------------------------


def shortlist(piece: Image.Image, products: list[dict]) -> list[dict]:
    vectors = product_vectors(products)
    if not vectors:
        return []
    query = embed([piece])[0]
    ranked = sorted((p for p in products if p["id"] in vectors), key=lambda p: -cosine(query, vectors[p["id"]]))
    # Six best matches, plus the best matches among the cheapest third for the budget.
    chosen = ranked[: SHORTLIST - 2]
    affordable = sorted(ranked, key=lambda p: p["price_kzt"])[: max(4, len(ranked) // 3)]
    ids = {p["id"] for p in affordable}
    chosen += [p for p in ranked if p["id"] in ids and p not in chosen][: SHORTLIST - len(chosen)]
    return [p | {"similarity": round(cosine(query, vectors[p["id"]]), 3)} for p in chosen]


def contact_sheet(products: list[dict]) -> Image.Image:
    cell = 256
    sheet = Image.new("RGB", (cell * 4, (cell + 24) * math.ceil(len(products) / 4)), "white")
    draw = ImageDraw.Draw(sheet)
    for i, p in enumerate(products):
        x, y = i % 4 * cell, i // 4 * (cell + 24)
        image = photo(p)
        if image:
            image.thumbnail((cell - 8, cell - 8))
            sheet.paste(image, (x + 4, y + 24))
        draw.text((x + 6, y + 3), f"#{i}", fill="black", font_size=18)
    return sheet


def judge(image: Image.Image, items: list[dict]) -> None:
    """Scores every shortlisted product against the concept, in place."""
    parts = [{"text": "Concept image:"}, image_part(image)]
    for item in items:
        parts += [{"text": f"Candidates for {item['role']} (wanted: {item['description']}):"},
                  image_part(contact_sheet(item["candidates"]))]
    parts.append({"text": """You are a strict interior designer. Real products must recreate the feeling of the concept image.
Score every numbered candidate of every role from 0 to 10: does it keep the concept's style, shape, material and colour, and would it look good next to the best candidates of the other roles? Use the full scale; 5 means acceptable, 8 or more means a designer would choose it. "reason" is one short sentence in English about what matches or clashes."""})
    result = ask_json(parts, obj(scores=arr(obj(
        role={"type": "STRING", "enum": [i["role"] for i in items]}, number=INTEGER, score=NUMBER, reason=STRING))))
    by_key = {(s["role"], s["number"]): s for s in result["scores"]}
    for item in items:
        for i, candidate in enumerate(item["candidates"]):
            score = by_key.get((item["role"], i), {})
            candidate["score"] = min(10, max(0, score.get("score", 0)))
            candidate["reason"] = score.get("reason", "Not scored")


def choose_set(items: list[dict], budget: int) -> tuple[list[int], int]:
    """Best total score within the budget; the cheapest set when nothing fits."""
    states: list[tuple[int, float, list[int]]] = [(0, 0.0, [])]
    for n, item in enumerate(items):
        weight = 1 / (n + 2)  # earlier items are more important in the room
        options = sorted(
            ((price + c["price_kzt"] * item["quantity"], score + weight * c["score"], picks + [i])
             for price, score, picks in states for i, c in enumerate(item["candidates"])),
            key=lambda s: (s[0], -s[1]),
        )
        states, best = [], -1.0
        for state in options:  # keep only sets that no cheaper set beats
            if state[1] > best:
                states.append(state)
                best = state[1]
    affordable = [s for s in states if s[0] <= budget]
    price, _, picks = max(affordable, key=lambda s: s[1]) if affordable else states[0]
    return picks, price


def match(run_id: str, concept: int) -> dict:
    run, image = load_run(run_id, concept)
    seen = read_concept(image)
    items, unmatched = [], []
    for item in seen["items"]:
        candidates = shortlist(crop(image, item["box_2d"]), prefilter(item, run["room"]))
        if candidates:
            items.append(item | {"candidates": candidates})
        else:
            unmatched.append(item["role"])
    if not items:
        raise UserError("Nothing in the catalogue fits this room and budget.")
    judge(image, items)
    picks, total = choose_set(items, run["room"]["budget"])
    for item, pick in zip(items, picks):
        item["pick"] = pick
    footprint = sum(math.prod(i["candidates"][i["pick"]]["dims_mm"][:2]) * i["quantity"] for i in items) / 1e6
    result = {
        "palette": seen["palette"], "extras": seen["extras"], "unmatched": unmatched, "items": items, "total": total,
        "within_budget": total <= run["room"]["budget"],
        "floor_share": round(footprint / (run["room"]["width"] * run["room"]["length"]), 2),
    }
    run.setdefault("matches", {})[str(concept)] = result
    save_run(run)
    return result


# --- Step 6: picture of the real set --------------------------------------------


def render(run_id: str, concept: int) -> dict:
    run, image = load_run(run_id, concept)
    result = run.get("matches", {}).get(str(concept))
    if not result:
        raise UserError("Find products for this concept first.")
    room = run["room"]
    parts = [{"text": "Image 1, the concept (use its architecture, light, textiles and decor):"}, image_part(image)]
    for n, item in enumerate(result["items"], 2):
        product = PRODUCTS[item["candidates"][item["pick"]]["id"]]
        w, d, h = product["dims_mm"]
        picture = photo(product)
        if picture:
            parts += [{"text": f"Image {n}, real {item['role']}, quantity {item['quantity']}, {w} x {d} x {h} mm (width, depth, height):"},
                      image_part(picture)]
    parts.append({"text": f"""Photorealistic photo of the concept room ({room['width']} x {room['length']} m) in which the furniture is replaced by exactly these real products. Keep each product's shape, colour, material and relative size as in its photo; do not improve or restyle it. Add no other furniture. No people, no text."""})
    write(RUNS / run_id / f"render{concept}.jpg", to_jpeg(make_image(parts)))
    return {"image": f"/files/{run_id}/render{concept}.jpg?t={int(time.time())}"}


# --- HTTP -----------------------------------------------------------------------


def number(body: dict, key: str, low: float, high: float) -> float:
    try:
        value = float(body[key])
    except (KeyError, TypeError, ValueError):
        raise UserError(f"{key} must be a number") from None
    if not low <= value <= high:
        raise UserError(f"{key} must be between {low:g} and {high:g}")
    return value


def handle(path: str, body: dict) -> dict:
    if path == "/api/concepts":
        text = str(body.get("text", "")).strip()[:2000]
        if not text:
            raise UserError("Describe the room you want first.")
        return make_concepts(text, number(body, "width", 1.5, 15), number(body, "length", 1.5, 15),
                             int(number(body, "budget", 10_000, 100_000_000)), int(number(body, "count", 1, 4)))
    concept = int(number(body, "concept", 0, 3))
    if path == "/api/match":
        return match(body.get("run", ""), concept)
    if path == "/api/render":
        return render(body.get("run", ""), concept)
    raise UserError("Unknown action")


class Handler(BaseHTTPRequestHandler):
    def reply(self, status: int, kind: str, data: bytes) -> None:
        self.send_response(status)
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self) -> None:
        path = self.path.partition("?")[0]
        if path == "/":
            return self.reply(200, "text/html; charset=utf-8", (HERE / "index.html").read_bytes())
        if found := re.fullmatch(r"/files/([0-9a-f]{12})/((?:concept|render)\d\.jpg)", path):
            file = RUNS / found[1] / found[2]
        elif found := re.fullmatch(r"/photo/([\w-]+)", path):
            file = PHOTOS / f"{found[1]}.jpg"
        else:
            return self.reply(404, "text/plain", b"Not found")
        if not file.exists():
            return self.reply(404, "text/plain", b"Not found")
        self.reply(200, "image/jpeg", file.read_bytes())

    def do_POST(self) -> None:
        # A JSON content type keeps other websites from spending the API key through this server.
        if self.headers.get_content_type() != "application/json":
            return self.reply(415, "application/json", b'{"error": "JSON only"}')
        try:
            body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))))
            if not isinstance(body, dict):
                raise UserError("Invalid request")
            status, result = 200, handle(self.path, body)
        except UserError as error:
            status, result = 400, {"error": str(error)}
        except Exception as error:
            traceback.print_exc()
            status, result = 500, {"error": f"Unexpected {type(error).__name__}, see the server log."}
        self.reply(status, "application/json", json.dumps(result, ensure_ascii=False).encode())


if __name__ == "__main__":
    port = int(os.environ.get("MOODBOARD_PORT", "8010"))
    if not os.environ.get("GEMINI_API_KEY"):
        print("Warning: GEMINI_API_KEY is not set. Add it to .env in the project root.")
    print(f"Moodboard: http://localhost:{port}  ({TEXT_MODEL}, {IMAGE_MODEL}, {EMBED_MODEL})", flush=True)
    ThreadingHTTPServer(("127.0.0.1", port), Handler).serve_forever()
