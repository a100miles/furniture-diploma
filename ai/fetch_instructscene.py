"""Fetch only the layout files of the InstructScene dataset (CC BY-NC-SA 4.0).

The published InstructScene.zip is ~5 GB, mostly renders, point-cloud features
and pickles. Layout statistics need three small files per scene, so this tool
reads the zip's central directory over HTTP range requests and downloads just
boxes.npz, relations.npy and dataset_stats.txt (~16 MB compressed for every
bedroom, living-room and dining-room scene). Pickle members are never fetched.
Each member's CRC-32 and size are checked against the central directory, and
an existing correct file is skipped, so an interrupted run can be resumed.

    python -m ai.fetch_instructscene --out .aula/instructscene

The output is untrusted research data: read it with numpy allow_pickle=False.
Do not commit it (.aula/ is ignored). See docs/ai-service.md.
"""
import argparse
import io
import json
import re
import struct
import zipfile
import zlib
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
from pathlib import Path, PurePosixPath

REPO = "chenguolin/InstructScene_dataset"
URL = "https://huggingface.co/datasets/{repo}/resolve/{revision}/InstructScene.zip"
LICENSE = "CC BY-NC-SA 4.0 (dataset card, huggingface.co/datasets/chenguolin/InstructScene_dataset)"
FILES = ("boxes.npz", "relations.npy")
# InstructScene/threed_front_<room>/<scene>/<file> or InstructScene/threed_front_<room>/dataset_stats.txt
MEMBER = re.compile(r"^InstructScene/threed_front_(bedroom|livingroom|diningroom)/"
                    r"(?:([A-Za-z0-9_.-]+)/(boxes\.npz|relations\.npy)|(dataset_stats\.txt))$")
LOCAL = struct.Struct("<4s5H3I2H")
AGENT = "aula-research-fetch/1.0 (+https://github.com/a100miles/furniture-diploma)"


class Http:
    """Byte ranges of one immutable remote file."""

    def __init__(self, url: str):
        import httpx
        self.client = httpx.Client(follow_redirects=True, timeout=60, headers={"User-Agent": AGENT})
        head = self.client.head(url)
        head.raise_for_status()
        # Read from the final (signed CDN) address; report the stable one.
        self.url, self.address, self.size = url, str(head.url), int(head.headers["content-length"])
        self.revision = next((r.headers["x-repo-commit"] for r in [*head.history, head]
                              if "x-repo-commit" in r.headers), None)

    def read(self, start: int, end: int) -> bytes:
        """Bytes start..end-1. Refuses servers that ignore the range."""
        response = self.client.get(self.address, headers={"Range": f"bytes={start}-{end - 1}"})
        response.raise_for_status()
        if response.status_code != 206:
            raise OSError(f"range request answered with {response.status_code}")
        return response.content


class Ranged(io.RawIOBase):
    """A seekable file over a range source, for reading the central directory."""

    def __init__(self, source):
        self.source, self.pos = source, 0

    def readable(self):
        return True

    def seekable(self):
        return True

    def tell(self):
        return self.pos

    def seek(self, offset, whence=0):
        self.pos = {0: offset, 1: self.pos + offset, 2: self.source.size + offset}[whence]
        return self.pos

    def readinto(self, buffer):
        end = min(self.pos + len(buffer), self.source.size)
        if end <= self.pos:
            return 0
        data = self.source.read(self.pos, end)
        buffer[:len(data)] = data
        self.pos += len(data)
        return len(data)


def wanted(infos, rooms=("bedroom", "livingroom", "diningroom")) -> list[zipfile.ZipInfo]:
    out = []
    for info in infos:
        match = MEMBER.match(info.filename)
        if match and match[1] in rooms and info.compress_type in (zipfile.ZIP_STORED, zipfile.ZIP_DEFLATED):
            out.append(info)
    return out


def target(out: Path, name: str) -> Path:
    """<out>/<room>/<scene>/<file>; the member pattern already rules out '..' and absolute paths."""
    match = MEMBER.match(name)
    if not match:
        raise ValueError(f"unexpected member {name}")
    parts = PurePosixPath(name).parts[1:]
    if any(p in ("", ".", "..") for p in parts):
        raise ValueError(f"unsafe member {name}")
    return out.joinpath(parts[0].removeprefix("threed_front_"), *parts[1:])


def extract(source, info: zipfile.ZipInfo) -> bytes:
    """One member from its local header, verified against the central directory."""
    guess = LOCAL.size + len(info.filename.encode()) + 256 + info.compress_size
    blob = source.read(info.header_offset, min(info.header_offset + guess, source.size))
    magic, *_, name_len, extra_len = LOCAL.unpack_from(blob)
    if magic != b"PK\x03\x04":
        raise ValueError(f"bad local header for {info.filename}")
    start = LOCAL.size + name_len + extra_len
    if len(blob) < start + info.compress_size:
        blob += source.read(info.header_offset + len(blob), info.header_offset + start + info.compress_size)
    raw = blob[start:start + info.compress_size]
    data = zlib.decompress(raw, -15) if info.compress_type == zipfile.ZIP_DEFLATED else raw
    if len(data) != info.file_size or zlib.crc32(data) != info.CRC:
        raise ValueError(f"checksum mismatch for {info.filename}")
    return data


def current(path: Path, info: zipfile.ZipInfo) -> bool:
    return path.is_file() and path.stat().st_size == info.file_size and zlib.crc32(path.read_bytes()) == info.CRC


def fetch(source, out: Path, rooms, limit: int | None = None, workers: int = 8) -> dict:
    infos = wanted(zipfile.ZipFile(io.BufferedReader(Ranged(source), buffer_size=1 << 20)).infolist(), rooms)
    by_scene: dict[tuple[str, str], list[zipfile.ZipInfo]] = {}
    stats = []
    for info in infos:
        match = MEMBER.match(info.filename)
        if match[4]:
            stats.append(info)
        else:
            by_scene.setdefault((match[1], match[2]), []).append(info)
    # Only scenes with both files; an optional per-room limit keeps smoke runs small.
    complete = sorted(k for k, v in by_scene.items() if {PurePosixPath(i.filename).name for i in v} == set(FILES))
    if limit:
        complete = [k for room in rooms for k in [c for c in complete if c[0] == room][:limit]]
    jobs = stats + [i for k in complete for i in by_scene[k]]

    def one(info):
        path = target(out, info.filename)
        if current(path, info):
            return "kept"
        data = extract(source, info)
        path.parent.mkdir(parents=True, exist_ok=True)
        tmp = path.with_suffix(path.suffix + ".part")
        tmp.write_bytes(data)
        tmp.replace(path)
        return "fetched"

    with ThreadPoolExecutor(max_workers=workers) as pool:
        results = list(pool.map(one, jobs))
    scenes: dict[str, int] = {}
    for room, _ in complete:
        scenes[room] = scenes.get(room, 0) + 1
    report = dict(source=getattr(source, "url", "local"), revision=getattr(source, "revision", None),
                  license=LICENSE, fetched_at=datetime.now(timezone.utc).isoformat(timespec="seconds"),
                  scenes=scenes, files=len(jobs), fetched=results.count("fetched"), kept=results.count("kept"))
    (out / "SOURCE.json").write_text(json.dumps(report, indent=2), encoding="utf8")
    return report


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--out", type=Path, default=Path(".aula/instructscene"))
    parser.add_argument("--rooms", default="bedroom,livingroom,diningroom")
    parser.add_argument("--revision", default="main", help="dataset commit; SOURCE.json records the one served")
    parser.add_argument("--limit", type=int, help="scenes per room type, for a smoke run")
    parser.add_argument("--workers", type=int, default=8)
    args = parser.parse_args()
    rooms = tuple(r.strip() for r in args.rooms.split(",") if r.strip())
    if not rooms or set(rooms) - {"bedroom", "livingroom", "diningroom"}:
        parser.error("rooms must be bedroom, livingroom and/or diningroom")
    if not 1 <= args.workers <= 16:
        parser.error("workers must be 1-16")
    args.out.mkdir(parents=True, exist_ok=True)
    report = fetch(Http(URL.format(repo=REPO, revision=args.revision)), args.out, rooms, args.limit, args.workers)
    print(json.dumps(report, indent=2))


if __name__ == "__main__":
    main()
