"""Download the room layouts of SpatialLM-Dataset (text files only, about 200 MB).

    python -m ai.fetch_spatiallm

54,778 rooms laid out by professional interior designers (Manycore Research, CC BY-NC 4.0): walls,
doors, windows and oriented furniture boxes in metres. The point clouds are not needed and are not
downloaded. Every archive is checked against the sha256 that Hugging Face records for the pinned
revision. The data stays in .aula, which git ignores; only aggregates and trained weights are
committed. The licence allows non-commercial use, which covers this diploma project.
"""
import argparse
import hashlib
import json
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

import httpx

REPO = "manycore-research/SpatialLM-Dataset"
REVISION = "ab8de0983f48490a0a8850baa32308982d6fbacc"
FILES = f"https://huggingface.co/datasets/{REPO}/resolve/{REVISION}"
TREE = f"https://huggingface.co/api/datasets/{REPO}/tree/{REVISION}/layout"


def digest(path: Path) -> str:
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def fetch(client: httpx.Client, url: str, target: Path, sha256: str | None) -> None:
    if target.is_file() and (sha256 is None or digest(target) == sha256):
        return
    part = target.with_suffix(target.suffix + ".part")
    for attempt in range(5):
        try:
            with client.stream("GET", url) as response:
                response.raise_for_status()
                with part.open("wb") as f:
                    for block in response.iter_bytes(1 << 16):
                        f.write(block)
            if sha256 and digest(part) != sha256:
                raise ValueError(f"{target.name} does not match its sha256")
            part.replace(target)
            return
        except (httpx.HTTPError, ValueError):
            if attempt == 4:
                raise


def main(root: Path):
    (root / "layout").mkdir(parents=True, exist_ok=True)
    with httpx.Client(follow_redirects=True, timeout=60) as client:
        listing = client.get(TREE)
        listing.raise_for_status()
        jobs = [(f"{FILES}/{f['path']}", root / f["path"], f["lfs"]["oid"])
                for f in listing.json() if f["path"].endswith(".zip")]
        jobs.append((f"{FILES}/split.csv", root / "split.csv", None))
        with ThreadPoolExecutor(6) as pool:
            list(pool.map(lambda job: fetch(client, *job), jobs))
    (root / "SOURCE.json").write_text(json.dumps(dict(
        dataset=f"https://huggingface.co/datasets/{REPO}/tree/{REVISION}", revision=REVISION,
        license="CC BY-NC 4.0", archives=len(jobs) - 1), indent=2) + "\n", encoding="utf8")
    print(f"{len(jobs) - 1} layout archives verified in {root}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("root", type=Path, nargs="?", default=Path(".aula/spatiallm"))
    main(parser.parse_args().root)
