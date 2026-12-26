"""Launch the local planner and its services from the repository root."""
import argparse
import os
from pathlib import Path
import shutil
import subprocess
import sys
import time

from .config import Settings
from .designer import Core
from .index import E5, Index, Unavailable
from .ingest import prepare
from .provider import Qwen, connect

ROOT = Path(__file__).resolve().parents[1]
FRONTEND = ROOT / "frontend"
SNAPSHOTS = {
    "design": ROOT / "ai/knowledge.json",
    "mebel_kz": ROOT / "pipeline/data/mebel_kz.json",
    "lifedeco_kz": ROOT / "pipeline/data/lifedeco_kz.csv",
}


def check_catalogues(cfg: Settings, check_only: bool):
    index = Index(cfg.data / "aula.sqlite", E5(cfg.data))
    counts = index.counts() if index.path.exists() else {}
    for source, file in SNAPSHOTS.items():
        if not counts.get(source) and not check_only:
            # Leave any existing collection (including another encoder) alone.
            if index.has_snapshot(source):
                raise Unavailable(f"Re-index {source} explicitly with the current encoder.")
            print(f"Indexing {file.name} for the first time…", flush=True)
            docs, report = prepare(source, file, 10000)
            if not docs or report["rejected"]:
                raise Unavailable(f"Import failed for {source}. Check the file with ai.ingest.")
            index.replace(source, docs)
            counts[source] = len(docs)
        print(f"{source} · {counts.get(source, 0):,} indexed")
    if not counts.get(cfg.source):
        raise Unavailable(f"Missing {cfg.source}. Import a snapshot or set AULA_SOURCE to an indexed store.")


def build_core(cfg: Settings) -> Path | None:
    """Compile the Go core: the address the planner talks to, and the part that places furniture."""
    go = shutil.which("go")
    if not go:
        print("Install Go 1.24 or later: the planner runs on the Go core.")
        return None
    target = (cfg.data / ("core.exe" if os.name == "nt" else "core")).resolve()
    if subprocess.run([go, "build", "-o", str(target), "./cmd/server"], cwd=ROOT / "core").returncode:
        print("The Go core did not compile. Check the messages above.", flush=True)
        return None
    return target


def launch(commands):
    children = []
    try:
        for name, args, cwd in commands:
            print(f"Starting {name}…", flush=True)
            children.append((name, subprocess.Popen(args, cwd=cwd)))
        while True:
            for name, child in children:
                if child.poll() is not None:
                    raise SystemExit(f"{name} stopped with exit code {child.returncode}. Check the messages above.")
            time.sleep(.5)
    except KeyboardInterrupt:
        pass
    finally:
        for _, child in reversed(children):
            if child.poll() is None:
                child.terminate()
            try:
                child.wait(timeout=5)
            except subprocess.TimeoutExpired:
                child.kill()
                child.wait()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="check local dependencies without starting servers or importing data")
    args = parser.parse_args()
    cfg = Settings.load()
    node = shutil.which("node")
    vite = FRONTEND / "node_modules/vite/bin/vite.js"
    if not node or not vite.is_file():
        parser.error("Install Node.js and run npm ci in frontend first.")
    try:
        check_catalogues(cfg, args.check)
    except Unavailable as exc:
        parser.error(str(exc))
    commands = []
    server = cfg.data / "llama" / ("llama-server.exe" if os.name == "nt" else "llama-server")
    model = cfg.data / "qwen.gguf"
    if cfg.provider == "llama" and cfg.base_url.rstrip("/") == Settings().base_url and server.is_file() and model.is_file():
        print(f"Local model · {model}")
        if not args.check and not Qwen(cfg).available():
            commands.append(("Qwen", [server, "--host", "127.0.0.1", "--port", "8081", "-m", model, "--alias",
                                     cfg.model, "-ngl", "99", "-c", "8192", "-np", "1", "--no-webui"], ROOT))
    elif cfg.provider == "gemini":
        print(f"Hosted model · {cfg.model}" if connect(cfg).available() else "Add GEMINI_API_KEY to .env for AI search.")
    else:
        print(f"Start {cfg.model} separately at {cfg.base_url} for AI search and placement instructions.")
    if not any((cfg.data / p).is_file() for p in ("plan/plan_net.onnx", "dfp/floorplan.onnx")):
        print("Install a floor plan model to enable apartment recognition. See docs/ai-service.md.")
    if args.check:
        print("Local file check complete. No servers started.")
        return
    if cfg.core_url.rstrip("/") == Settings().core_url and not Core(cfg.core_url).available():
        core = build_core(cfg)
        if not core:
            raise SystemExit(1)
        commands.append(("Core", [core], ROOT / "core"))
    os.environ.setdefault("VITE_API_PROXY", cfg.core_url)
    commands.extend([
        ("AI service", [sys.executable, "-m", "uvicorn", "ai.api:app", "--host", "127.0.0.1", "--port", "8001"], ROOT),
        ("Planner", [node, vite, "--host", "127.0.0.1", "--port", "5173", "--strictPort"], FRONTEND),
    ])
    print("Open http://127.0.0.1:5173/planner when ready. Press Ctrl+C to stop.")
    launch(commands)


if __name__ == "__main__":
    main()
