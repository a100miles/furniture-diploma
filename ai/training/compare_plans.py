"""Compare floor plan models on test drawings, through the same code the service runs.

    python -m ai.training.compare_plans .aula/train/cubicasa --model .aula/plan/plan_net.onnx
    python -m ai.training.compare_plans .aula/train/cubicasa --model .aula/dfp/floorplan.onnx

Every drawing is cropped to the flat, as people upload it, and each model gets the view it was
trained for. OCR is off: this measures what the drawing alone tells. --part 0/3 runs a third.
"""
import argparse
import json
from pathlib import Path

import numpy as np
from PIL import Image

from ai.floorplan import OPENING, SIZE, WALL, PlanNet, Segmenter, analyze, prepare


def crop(image: Image.Image, label: np.ndarray):
    ys, xs = np.nonzero((label > 0) & (label < 15))
    pad = 12
    box = max(0, xs.min() - pad), max(0, ys.min() - pad), min(SIZE, xs.max() + pad), min(SIZE, ys.max() + pad)
    return image.crop(box), label[box[1]:box[3], box[0]:box[2]]


def view(label: np.ndarray, padded: bool) -> np.ndarray:
    """The label in the model's square view, 0 on added page."""
    h, w = label.shape
    step = (max(h, w) / SIZE,) * 2 if padded else (h / SIZE, w / SIZE)
    ys, xs = ((np.arange(SIZE) + .5) * step[0]).astype(int), ((np.arange(SIZE) + .5) * step[1]).astype(int)
    out = np.zeros((SIZE, SIZE), int)
    inside = np.ix_(ys < h, xs < w)
    out[inside] = label[ys[ys < h]][:, xs[xs < w]]
    return out


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("data", type=Path)
    parser.add_argument("--split", default="test")
    parser.add_argument("--model", type=Path, required=True)
    parser.add_argument("--limit", type=int, default=150)
    parser.add_argument("--part", default="0/1")
    args = parser.parse_args()
    np.seterr(all="ignore")
    model = (Segmenter if "dfp" in args.model.parts else PlanNet)(args.model)
    index = np.load(args.data / f"{args.split}.npz")
    part, parts = map(int, args.part.split("/"))
    rows = np.random.default_rng(0).permutation(len(index["name"]))[:args.limit][part::parts]
    for i in rows:
        name = index["name"][i]
        image = Image.open(args.data / args.split / f"{name}.jpg").convert("RGB")
        label = np.asarray(Image.open(args.data / args.split / f"{name}.png")) >> 4
        image, label = crop(image, label)
        seen = []

        def once(pixels):
            if not seen:
                seen.append(model(pixels))
            return seen[0]
        once.name, once.padded = model.name, model.padded
        guess = once(prepare(image, model.padded)[0]).boundary
        truth = view(label, model.padded)
        known = truth != 15
        result = analyze(image, once)
        row = dict(name=str(name), rooms=len(result.rooms), mpp=float(index["mpp"][i]), found=result.scale.metres_per_pixel,
                   source=result.scale.source, spread=seen[0].spread)
        for key, a, b in (("wall", guess == WALL, truth == 3), ("opening", guess == OPENING, (truth == 1) | (truth == 2))):
            row[key] = [int((a & b & known).sum()), int(((a | b) & known).sum())]
        print(json.dumps(row), flush=True)


def summary(rows: list[dict]) -> dict:
    """Pooled IoU, and the ratio by which every length would be wrong."""
    scaled = [r for r in rows if r["found"] and np.isfinite(r["mpp"])]
    off = np.array([max(r["found"], r["mpp"]) / min(r["found"], r["mpp"]) - 1 for r in scaled])
    return dict(plans=len(rows), **{f"{k}_iou": round(sum(r[k][0] for r in rows) / sum(r[k][1] for r in rows), 3) for k in ("wall", "opening")},
                rooms=round(float(np.mean([r["rooms"] for r in rows])), 1), with_scale=len(scaled),
                size_error_median=round(float(np.median(off)), 3), size_error_p90=round(float(np.percentile(off, 90)), 3),
                within_10=round(float((off < .1).mean()), 3), within_25=round(float((off < .25).mean()), 3))


if __name__ == "__main__":
    main()
