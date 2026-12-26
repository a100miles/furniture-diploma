"""Fetch the ProcTHOR-10K houses and the ProcTHOR asset sizes (both Apache-2.0).

    python -m ai.fetch_procthor --out .aula/procthor

ProcTHOR-10K (allenai/procthor-10k) stores its houses in Git LFS. The official
loader (the `prior` package) runs code from that repository; this tool only
downloads data. Each split is checked against the SHA-256 and size in its LFS
pointer at a pinned commit. Object sizes come from asset-database.json in
allenai/procthor, checked against its Git blob hash. Existing correct files are
kept, so a run can be repeated. Houses are procedurally generated, not
measured homes. Do not commit the output (.aula/ is ignored).
"""
import argparse
import hashlib
import json
from datetime import datetime, timezone
from pathlib import Path

HOUSES = "allenai/procthor-10k"
HOUSES_COMMIT = "439193522244720b86d8c81cde2e51e3a4d150cf"
ASSETS = "allenai/procthor"
ASSETS_COMMIT = "53d5bd4c8c96a699e6a615dc390abb670cc9d353"
ASSET_PATH = "procthor/databases/asset-database.json"
SPLITS = ("train", "val", "test")
AGENT = "aula-research-fetch/1.0 (+https://github.com/a100miles/furniture-diploma)"
LICENSE = "Apache-2.0 (allenai/procthor-10k and allenai/procthor)"


def pointer(text: str) -> tuple[str, int]:
    """(sha256, size) from a Git LFS pointer file."""
    fields = dict(line.split(" ", 1) for line in text.strip().splitlines() if " " in line)
    if not fields.get("version", "").startswith("https://git-lfs.github.com/spec/") or \
            not fields.get("oid", "").startswith("sha256:"):
        raise ValueError("not a Git LFS pointer")
    return fields["oid"].removeprefix("sha256:"), int(fields["size"])


def blob(data: bytes) -> str:
    """Git's SHA-1 of a file's content, as GitHub reports it."""
    return hashlib.sha1(b"blob %d\0" % len(data) + data).hexdigest()


def save(path: Path, data: bytes):
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = path.with_suffix(path.suffix + ".part")
    tmp.write_bytes(data)
    tmp.replace(path)


def fetch(client, out: Path, splits=SPLITS) -> dict:
    def get(url):
        response = client.get(url)
        response.raise_for_status()
        return response

    report = dict(houses=f"https://github.com/{HOUSES}/tree/{HOUSES_COMMIT}", houses_commit=HOUSES_COMMIT,
                  assets=f"https://github.com/{ASSETS}/blob/{ASSETS_COMMIT}/{ASSET_PATH}",
                  assets_commit=ASSETS_COMMIT, license=LICENSE, files={})
    for split in splits:
        name = f"{split}.jsonl.gz"
        digest, size = pointer(get(f"https://raw.githubusercontent.com/{HOUSES}/{HOUSES_COMMIT}/{name}").text)
        path = out / name
        if path.is_file() and path.stat().st_size == size and hashlib.sha256(path.read_bytes()).hexdigest() == digest:
            status = "kept"
        else:
            data = get(f"https://media.githubusercontent.com/media/{HOUSES}/{HOUSES_COMMIT}/{name}").content
            if len(data) != size or hashlib.sha256(data).hexdigest() != digest:
                raise ValueError(f"{name}: SHA-256 or size does not match the LFS pointer")
            save(path, data)
            status = "fetched"
        report["files"][name] = dict(sha256=digest, size=size, status=status)
    expected = get(f"https://api.github.com/repos/{ASSETS}/contents/{ASSET_PATH}?ref={ASSETS_COMMIT}").json()["sha"]
    path = out / "asset-database.json"
    if path.is_file() and blob(path.read_bytes()) == expected:
        status = "kept"
    else:
        data = get(f"https://raw.githubusercontent.com/{ASSETS}/{ASSETS_COMMIT}/{ASSET_PATH}").content
        if blob(data) != expected:
            raise ValueError("asset-database.json: Git blob hash does not match")
        save(path, data)
        status = "fetched"
    report["files"]["asset-database.json"] = dict(git_blob=expected, status=status)
    report["fetched_at"] = datetime.now(timezone.utc).isoformat(timespec="seconds")
    (out / "SOURCE.json").write_text(json.dumps(report, indent=2), encoding="utf8")
    return report


def main():
    import httpx
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--out", type=Path, default=Path(".aula/procthor"))
    parser.add_argument("--splits", default=",".join(SPLITS))
    args = parser.parse_args()
    splits = tuple(s for s in args.splits.split(",") if s)
    if not splits or set(splits) - set(SPLITS):
        parser.error("splits must be train, val and/or test")
    with httpx.Client(follow_redirects=True, timeout=120, headers={"User-Agent": AGENT}) as client:
        print(json.dumps(fetch(client, args.out, splits), indent=2))


if __name__ == "__main__":
    main()
