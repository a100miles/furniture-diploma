"""Render the training set for the floor plan CNN to disk.

    python -m ai.training.prepare --out .aula/train/plans

Images are JPEGs, labels one PNG per image (boundary * 16 + room), and index.npz holds the true
metres per pixel. Drawing ahead of time keeps the GPU busy without a PyTorch process per worker.
"""
import argparse
import os
from concurrent.futures import ProcessPoolExecutor
from pathlib import Path

import cv2
import numpy as np

from . import plans, render


def draw(job):
    chunk, folder, start, seed = job
    cv2.setNumThreads(1)
    rng = np.random.default_rng(seed)
    done = []
    for k, plan in enumerate(chunk):
        name = f"{start + k:06d}"
        try:
            image, boundary, rooms, mpp = render.render(plan, rng)
        except (ValueError, cv2.error):
            continue  # a degenerate polygon
        if (boundary == render.WALL).sum() < 400 or not np.isfinite(mpp):
            continue
        cv2.imwrite(f"{folder}/{name}.jpg", image[..., ::-1], [cv2.IMWRITE_JPEG_QUALITY, 95])
        cv2.imwrite(f"{folder}/{name}.png", boundary * 16 + rooms)
        done.append((name, plan.key, mpp))
    return done


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--data", type=Path, default=Path(".aula"))
    parser.add_argument("--out", type=Path, default=Path(".aula/train/plans"))
    parser.add_argument("--workers", type=int, default=min(10, os.cpu_count() or 4))
    args = parser.parse_args()
    np.seterr(all="ignore")
    for split, copies in (("train", (2, 4)), ("val", (1, 1)), ("test", (1, 1))):
        rng = np.random.default_rng(29)
        source = [plans.resplan(args.data / "resplan", split), plans.spatiallm(args.data / "spatiallm", (split,), rng)]
        print(split, "plans:", len(source[0]), "ResPlan,", len(source[1]), "SpatialLM", flush=True)
        work = [p for part, n in zip(source, copies) for p in part * n]
        rng.shuffle(work)
        folder = args.out / split
        folder.mkdir(parents=True, exist_ok=True)
        size = 200
        jobs = [(work[i:i + size], str(folder), i, 1000 * i + 29) for i in range(0, len(work), size)]
        with ProcessPoolExecutor(args.workers) as pool:
            rows = [r for part in pool.map(draw, jobs) for r in part]
        np.savez(args.out / f"{split}.npz", name=[r[0] for r in rows], key=[r[1] for r in rows],
                 mpp=np.array([r[2] for r in rows], np.float32))
        print(split, "images:", len(rows), flush=True)


if __name__ == "__main__":
    main()
