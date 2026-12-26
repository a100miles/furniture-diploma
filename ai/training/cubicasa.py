"""Real floor plan drawings from CubiCasa5K (CC BY-NC-SA 4.0) as training images.

    python -m ai.training.cubicasa .aula/cubicasa/cubicasa5k.zip --out .aula/train/cubicasa

Download: https://zenodo.org/records/2613548

The annotations are drawn over F1_scaled.png, where one pixel is one centimetre, so these drawings
teach the metric scale as well. Files are read straight from the archive.
"""
import argparse
import io
import os
import re
import zipfile
from concurrent.futures import ProcessPoolExecutor
from pathlib import Path
from xml.etree import ElementTree

import cv2
import numpy as np

from .plans import BALCONY, BATHROOM, BEDROOM, CLOSET, HALL, KITCHEN, LIVING, OTHER
from .render import DOOR, SIZE, WALL, WINDOW

UNKNOWN = 15  # not labelled: the loss ignores it
SPACES = {"Bedroom": BEDROOM, "Bath": BATHROOM, "LivingRoom": LIVING, "Kitchen": KITCHEN, "Entry": HALL, "Hall": HALL,
          "DraughtLobby": HALL, "Closet": CLOSET, "Storage": CLOSET, "DressingRoom": CLOSET, "Utility": CLOSET,
          "TechnicalRoom": CLOSET, "Outdoor": BALCONY, "Dining": LIVING, "Den": LIVING, "Sauna": BATHROOM, "Room": OTHER,
          "Garage": OTHER, "Office": BEDROOM, "Library": BEDROOM, "RecreationRoom": LIVING, "Alcove": BEDROOM}
MATRIX = re.compile(r"matrix\(([^)]*)\)")


def polygon(node) -> np.ndarray | None:
    shape = next((c for c in node if c.tag.endswith("polygon")), None)
    if shape is None:
        return None
    points = [[float(v) for v in p.split(",")] for p in shape.get("points", "").split()]
    return np.array(points) if len(points) >= 3 else None


def shapes(svg: bytes):
    """(class, polygon in image pixels) of walls, openings and rooms."""
    def walk(node, m):
        found = MATRIX.search(node.get("transform", ""))
        if found:
            a, b, c, d, e, f = (float(v) for v in re.split(r"[ ,]+", found[1].strip()))
            m = m @ np.array([[a, c, e], [b, d, f], [0, 0, 1]])
        name = node.get("class", "")
        if name.split(" ")[0] in ("Wall", "Door", "Window", "Space", "Column"):
            points = polygon(node)
            if points is not None:
                yield name, points @ m[:2, :2].T + m[:2, 2]
        if not name.startswith(("FixedFurniture", "SelectionControls", "Dimension")):
            for child in node:
                yield from walk(child, m)

    yield from walk(ElementTree.fromstring(svg), np.eye(3))


def convert(job):
    archive, names, folder = job
    cv2.setNumThreads(1)
    done = []
    with zipfile.ZipFile(archive) as z:
        for index, name in names:
            image = cv2.imdecode(np.frombuffer(z.read(f"cubicasa5k{name}F1_scaled.png"), np.uint8), cv2.IMREAD_COLOR)
            if image is None:
                continue
            h, w = image.shape[:2]
            side = max(h, w)
            square = np.full((side, side, 3), np.median(image[:3], (0, 1)).astype(np.uint8), np.uint8)
            square[:h, :w] = image
            k = SIZE / side
            boundary, rooms = np.zeros((SIZE, SIZE), np.uint8), np.zeros((SIZE, SIZE), np.uint8)
            order = {"Space": 0, "Wall": 1, "Column": 1, "Window": 2, "Door": 3}
            for kind, points in sorted(shapes(z.read(f"cubicasa5k{name}model.svg")), key=lambda s: order[s[0].split(" ")[0]]):
                first, *rest = kind.split(" ")
                ring = [np.round(points * k * 16).astype(np.int32)]
                if first == "Space":
                    cv2.fillPoly(rooms, ring, SPACES.get(rest[0] if rest else "", UNKNOWN), cv2.LINE_8, 4)
                else:
                    cv2.fillPoly(boundary, ring, {"Window": WINDOW, "Door": DOOR}.get(first, WALL), cv2.LINE_8, 4)
            if (boundary == WALL).sum() < 400:
                continue
            rooms[boundary > 0] = 0
            key = f"{index:06d}"
            cv2.imwrite(f"{folder}/{key}.jpg", cv2.resize(square, (SIZE, SIZE), interpolation=cv2.INTER_AREA),
                        [cv2.IMWRITE_JPEG_QUALITY, 95])
            cv2.imwrite(f"{folder}/{key}.png", boundary * 16 + rooms)
            done.append((key, name, .01 / k))
    return done


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("archive", type=Path)
    parser.add_argument("--out", type=Path, default=Path(".aula/train/cubicasa"))
    parser.add_argument("--workers", type=int, default=min(8, os.cpu_count() or 4))
    args = parser.parse_args()
    for split in ("train", "val", "test"):
        with zipfile.ZipFile(args.archive) as z:
            names = [n.strip() for n in io.TextIOWrapper(z.open(f"cubicasa5k/{split}.txt")) if n.strip()]
        folder = args.out / split
        folder.mkdir(parents=True, exist_ok=True)
        rows = list(enumerate(names))
        jobs = [(args.archive, rows[i::args.workers * 4], folder) for i in range(args.workers * 4)]
        with ProcessPoolExecutor(args.workers) as pool:
            done = sorted(r for part in pool.map(convert, jobs) for r in part)
        np.savez(args.out / f"{split}.npz", name=[r[0] for r in done], key=[r[1] for r in done],
                 mpp=np.array([r[2] for r in done], np.float32), real=True)
        print(split, len(done), "of", len(names), flush=True)


if __name__ == "__main__":
    main()
