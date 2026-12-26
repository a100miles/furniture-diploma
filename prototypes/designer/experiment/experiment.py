# /// script
# requires-python = ">=3.12"
# dependencies = ["pillow>=12.1"]
# ///
"""Compares three ways of choosing furniture on the same requests. See README.md.

uv run experiment.py run | render | judge | vote | report
"""

import json
import math
import random
import re
import subprocess
import sys
import threading
import time
import uuid
from concurrent.futures import ThreadPoolExecutor
from http.server import ThreadingHTTPServer
from itertools import combinations
from pathlib import Path
from statistics import mean, median

from PIL import Image, ImageDraw

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent))
import app  # noqa: E402
import server as base  # noqa: E402

METHODS = app.METHODS
REQUESTS = json.loads((HERE / "requests.json").read_text())
WORK = HERE.parent / ".cache/experiment"  # pictures and logs
RESULTS = HERE / "results"
VOTES = RESULTS / "votes"
JUDGE_MODEL = "gemini-3.1-pro-preview"  # not the model that chooses the furniture

# --- run: one brief per request, then every method on that brief ------------------------


def run_one(request_id: str) -> None:
    request = next(r for r in REQUESTS if r["id"] == request_id)
    calls, phase, original = [], ["brief"], base.gemini

    def logged(model: str, method: str, body: dict) -> dict:
        start = time.time()
        response = original(model, method, body)
        usage = response.get("usageMetadata", {})
        calls.append({"phase": "image" if model == base.IMAGE_MODEL else phase[0], "model": model, "seconds": time.time() - start,
                      "tokens_in": usage.get("promptTokenCount", 0),
                      "tokens_out": usage.get("candidatesTokenCount", 0) + usage.get("thoughtsTokenCount", 0)})
        return response

    base.gemini = logged
    run = app.make_concepts(request | {"count": 1, "method": "image"})
    record = {"request": request_id, "run": run["id"], "methods": {}}
    # "sets" builds on the scores of "text", so text always runs before it.
    for method in random.Random(request_id).choice([("image", "text", "sets"), ("text", "sets", "image"), ("text", "image", "sets")]):
        phase[0], start = method, time.time()
        try:
            design = app.make_design({"run": run["id"], "concept": 0, "method": method})
            best = design["proposals"][0]
            items = sorted(n["product"] for n in best["nodes"])
            record["methods"][method] = {"products": items, "price": sum(design["products"][i]["price_kzt"] for i in items),
                                         "left_out": best["left_out"], "rank": best["rank"]}
        except base.UserError as error:
            if "Gemini" in str(error):  # network or quota: not a result, the request is run again later
                raise
            record["methods"][method] = {"error": str(error)}
        record["methods"][method]["seconds"] = time.time() - start
    record["methods"]["image"]["seconds"] += sum(c["seconds"] for c in calls if c["model"] == base.IMAGE_MODEL)
    record["calls"] = calls
    app.save(WORK / "runs" / f"{request_id}.json", record)


def run_all() -> None:
    app.build_solver()

    def child(request: dict) -> str:
        if (WORK / "runs" / f"{request['id']}.json").exists():
            return f"{request['id']}: done before"
        done = subprocess.run([sys.executable, __file__, "run-one", request["id"]], capture_output=True, text=True)
        return f"{request['id']}: {'ok' if done.returncode == 0 else 'FAILED ' + done.stderr.strip().splitlines()[-1]}"

    with ThreadPoolExecutor(3) as pool:
        for line in pool.map(child, REQUESTS):
            print(line, flush=True)


def records() -> list[dict]:
    """Finished requests in which every method produced a design."""
    found = [app.load(WORK / "runs" / f"{r['id']}.json") for r in REQUESTS]
    return [r for r in found if r and all("error" not in m for m in r["methods"].values())]


# --- render: one card per design, without any hint of the method ---------------------------


def card(record: dict, method: str) -> Path:
    return WORK / "cards" / f"{uuid.uuid5(uuid.NAMESPACE_OID, record['run'] + method).hex}.jpg"


def render() -> None:
    server = ThreadingHTTPServer(("127.0.0.1", 0), app.Handler)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    shots = WORK / "shots"
    shots.mkdir(parents=True, exist_ok=True)
    jobs = [{"run": r["run"], "method": m, "name": card(r, m).stem} for r in records() for m in METHODS]
    script = shots / "render.js"
    importmap = re.search(r'<script type="importmap">.*?</script>', (app.HERE / "index.html").read_text(), re.S)[0]
    todo = [j for j in jobs if not (shots / f"{j['name']}.png").exists()]
    subprocess.run(["playwright-cli", "-s=experiment", "open", "about:blank"], cwd=shots, check=True, capture_output=True)
    try:
        for i in range(0, len(todo), 6):
            script.write_text((HERE / "render.js").read_text().replace("IMPORTMAP", importmap).replace("PORT", str(server.server_port))
                              .replace("OUT", str(shots)).replace("JOBS", json.dumps(todo[i : i + 6])))
            done = subprocess.run(["playwright-cli", "-s=experiment", "run-code", f"--filename={script}"], cwd=shots, capture_output=True, text=True)
            if '"rendered"' not in done.stdout:
                sys.exit(f"Rendering failed: {done.stdout[:600]}")
            print(i + len(todo[i : i + 6]), "of", len(todo), flush=True)
    finally:
        subprocess.run(["playwright-cli", "-s=experiment", "close"], cwd=shots, capture_output=True)
    for record in records():
        for method in METHODS:
            design = app.load(app.design_file(app.RUNS / record["run"], 0, method))
            items = list(dict.fromkeys(n["product"] for n in design["proposals"][0]["nodes"]))
            items.sort(key=lambda i: (-app.SHARE.get(design["products"][i]["role"], 0), i))
            compose(shots / f"{card(record, method).stem}.png", items, card(record, method))


def compose(shot: Path, items: list[str], out: Path) -> None:
    cell, columns = 225, 4
    room = Image.open(shot).convert("RGB")
    sheet = Image.new("RGB", (900, room.height + (cell + 24) * math.ceil(len(items) / columns)), "white")
    sheet.paste(room, (0, 0))
    draw = ImageDraw.Draw(sheet)
    for i, item in enumerate(items):
        x, y = i % columns * cell, room.height + i // columns * (cell + 24)
        draw.text((x + 8, y + 4), base.PRODUCTS[item]["role"].replace("_", " "), fill="black", font_size=16)
        if photo := base.photo(base.PRODUCTS[item]):
            photo.thumbnail((cell - 10, cell - 10))
            sheet.paste(photo, (x + 5, y + 24))
    base.write(out, base.to_jpeg(sheet))


# --- judge: a preliminary automatic blind ranking ---------------------------------------------


def judge() -> None:
    base.TEXT_MODEL = JUDGE_MODEL

    def ask(job: tuple[dict, int]) -> dict:
        record, turn = job
        order = list(METHODS)
        random.Random(record["request"]).shuffle(order)
        order = order[turn:] + order[:turn]  # every method is shown first, second and third once
        text = next(r["text"] for r in REQUESTS if r["id"] == record["request"])
        parts = [{"text": f"A client asked for this room: {json.dumps(text, ensure_ascii=False)}\nThree designers furnished the same room with the same budget. Each image has a simplified 3D view of the layout on top and photos of the real products below it."}]
        for name, method in zip("ABC", order):
            parts += [{"text": f"Design {name}:"}, base.image_part(Image.open(card(record, method)))]
        parts.append({"text": "Judge as an experienced interior designer. Which room would the client be happiest with? Consider how well the real products go together, how well they suit the wishes, and whether the layout is sensible. The 3D view is simplified: take the look of the furniture from the photos. Rank all three designs, best first."})
        names = {"type": "STRING", "enum": ["A", "B", "C"]}
        for _ in range(3):
            answer = base.ask_json(parts, base.obj(reason=base.STRING, ranking=base.arr(names)))
            if sorted(answer["ranking"]) == ["A", "B", "C"]:
                break
        else:
            raise base.UserError(f"No valid ranking for {record['request']}")
        by_name = dict(zip("ABC", order))
        return {"request": record["request"], "shown": order, "ranking": [by_name[n] for n in answer["ranking"]], "reason": answer["reason"]}

    with ThreadPoolExecutor(4) as pool:
        answers = list(pool.map(ask, [(r, turn) for r in records() for turn in range(3)]))
    RESULTS.mkdir(exist_ok=True)
    (RESULTS / "judge.json").write_text(json.dumps({"model": JUDGE_MODEL, "answers": answers}, ensure_ascii=False, indent=1))


# --- vote: the same blind ranking by people ------------------------------------------------------


class VoteHandler(base.Handler):
    def do_GET(self) -> None:
        path = self.path.partition("?")[0]
        if path == "/":
            return self.reply(200, "text/html; charset=utf-8", (HERE / "vote.html").read_bytes())
        if path == "/tasks":
            texts = {r["id"]: r["text"] for r in REQUESTS}
            tasks = []
            for r in records():
                cards = [card(r, m).name for m in METHODS]
                random.shuffle(cards)
                tasks.append({"request": r["request"], "text": texts[r["request"]], "cards": cards})
            random.shuffle(tasks)
            return self.reply(200, "application/json", json.dumps(tasks, ensure_ascii=False).encode())
        file = WORK / "cards" / Path(path).name
        if path.startswith("/cards/") and file.is_file():
            return self.reply(200, "image/jpeg", file.read_bytes())
        self.reply(404, "text/plain", b"Not found")

    def do_POST(self) -> None:
        if self.headers.get_content_type() != "application/json":
            return self.reply(415, "application/json", b"{}")
        body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))))
        methods = {card(r, m).name: (r["request"], m) for r in records() for m in METHODS}
        try:
            voter = uuid.UUID(body["voter"]).hex
            ranking = [methods[c] for c in body["ranking"]]
            if len({m for _, m in ranking}) != 3 or len({r for r, _ in ranking}) != 1:
                raise ValueError
        except (KeyError, ValueError, TypeError, AttributeError):
            return self.reply(400, "application/json", b"{}")
        votes = app.load(VOTES / f"{voter}.json") or {}
        votes[ranking[0][0]] = [m for _, m in ranking]
        app.save(VOTES / f"{voter}.json", votes)
        self.reply(200, "application/json", b"{}")

    def log_message(self, *args: object) -> None:
        pass


def vote() -> None:
    print("Blind comparison: http://localhost:8030  (open it anew for every person)", flush=True)
    ThreadingHTTPServer(("127.0.0.1", 8030), VoteHandler).serve_forever()


# --- report -----------------------------------------------------------------------------------------


def sign_test(wins: int, losses: int) -> float:
    """Exact two-sided sign test."""
    n = wins + losses
    return min(1, 2 * sum(math.comb(n, k) for k in range(min(wins, losses) + 1)) / 2**n) if n else 1


def compare(rankings: dict[str, list[list[str]]], same: dict[str, set]) -> str:
    """The request is the unit: several rankings of one request are averaged first."""
    ranks = {m: [mean(r.index(m) + 1 for r in rows) for rows in rankings.values()] for m in METHODS}
    lines = ["| Method | Mean place (1 best) | Ranked first |", "|---|---|---|"]
    everything = [r for rows in rankings.values() for r in rows]
    for m in METHODS:
        lines.append(f"| {m} | {mean(ranks[m]):.2f} | {sum(r[0] == m for r in everything)} of {len(everything)} |")
    lines += ["", "| Pair | Requests won | Same products | Tied | p (sign test) |", "|---|---|---|---|---|"]
    for a, b in combinations(METHODS, 2):
        won = lost = tied = equal = 0
        for request, rows in rankings.items():
            if frozenset((a, b)) in same[request]:
                equal += 1
                continue
            share = mean(r.index(a) < r.index(b) for r in rows)
            won, lost, tied = won + (share > 0.5), lost + (share < 0.5), tied + (share == 0.5)
        lines.append(f"| {a} : {b} | {won} : {lost} | {equal} | {tied} | {sign_test(won, lost):.2f} |")
    return "\n".join(lines)


def report() -> None:
    data = records()
    same = {r["request"]: {frozenset(p) for p in combinations(METHODS, 2)
                           if r["methods"][p[0]]["products"] == r["methods"][p[1]]["products"]} for r in data}
    failed = [r for r in (app.load(WORK / "runs" / f"{q['id']}.json") for q in REQUESTS) if r and r not in data]
    out = [f"# Results\n\n{len(data)} of {len(REQUESTS)} requests. Made by `experiment.py report`.\n"]
    for r in failed:
        out.append(f"- left out, {r['request']}: " + "; ".join(f"{m}: {v['error']}" for m, v in r["methods"].items() if "error" in v))
    out += ["\n## Cost of choosing\n", "| Method | Median time, s | Mean model calls | Mean tokens in / out | Pictures | Median set price, KZT | Roles left out |", "|---|---|---|---|---|---|---|"]
    for m in METHODS:
        phases = ("text", "sets") if m == "sets" else (m,)
        calls = [[c for c in r["calls"] if c["phase"] in phases] for r in data]
        seconds = [sum(r["methods"][p]["seconds"] for p in phases) for r in data]
        out.append(f"| {m} | {median(seconds):.0f} | {mean(map(len, calls)):.1f} | {mean(sum(c['tokens_in'] for c in cs) for cs in calls):.0f} / "
                   f"{mean(sum(c['tokens_out'] for c in cs) for cs in calls):.0f} | {mean(sum(c['model'] == base.IMAGE_MODEL for c in cs) for cs in calls):.0f} | "
                   f"{median(r['methods'][m]['price'] for r in data):,.0f} | {sum(len(r['methods'][m]['left_out']) for r in data)} |")
    if judged := app.load(RESULTS / "judge.json"):
        rankings: dict[str, list[list[str]]] = {}
        for a in judged["answers"]:
            rankings.setdefault(a["request"], []).append(a["ranking"])
        firsts = [sum(a["shown"].index(a["ranking"][0]) == i for a in judged["answers"]) for i in range(3)]
        out += [f"\n## Automatic blind judge ({judged['model']}), preliminary\n", compare(rankings, same),
                f"\nWinner shown first / second / third: {firsts[0]} / {firsts[1]} / {firsts[2]}."]
    if rated := app.load(RESULTS / "claude_blind.json"):
        rows = [a["places"] for a in rated["answers"]]
        out += [f"\n## {rated['rater']}, preliminary\n", f"{len(rows)} requests, not enough for a conclusion.\n", "| Method | Mean place (1 best) |", "|---|---|",
                *(f"| {m} | {mean(r[m] for r in rows):.2f} |" for m in METHODS), "\n| Pair | Better in, requests | Tied |\n|---|---|---|",
                *(f"| {a} : {b} | {sum(r[a] < r[b] for r in rows)} : {sum(r[a] > r[b] for r in rows)} | {sum(r[a] == r[b] for r in rows)} |" for a, b in combinations(METHODS, 2))]
    people = [app.load(p) for p in sorted(VOTES.glob("*.json"))]
    if people:
        rankings = {}
        for votes in people:
            for request, ranking in votes.items():
                rankings.setdefault(request, []).append(ranking)
        out += [f"\n## People, blind ({len(people)}), main result\n", compare(rankings, same)]
    else:
        out.append("\n## People, blind, main result\n\nNo votes yet. Run `experiment.py vote`.")
    RESULTS.mkdir(exist_ok=True)
    (RESULTS / "report.md").write_text("\n".join(out) + "\n")
    print("\n".join(out))


if __name__ == "__main__":
    command = sys.argv[1] if len(sys.argv) > 1 else ""
    if command == "run-one":
        run_one(sys.argv[2])
    elif command in ("run", "render", "judge", "vote", "report"):
        {"run": run_all, "render": render, "judge": judge, "vote": vote, "report": report}[command]()
    else:
        sys.exit(__doc__)
