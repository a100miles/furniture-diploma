"""Train the floor plan CNN on rendered and real plans together.

    python -m ai.training.train_plans --minutes 60 --real .aula/train/cubicasa --out .aula/train/plan_net.pt

Rendered plans have exact labels and scale in endless styles; CubiCasa5K adds real drawings.
"""
import argparse
import json
import math
import threading
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

import cv2
import numpy as np
import torch
from torch.nn import functional as F

from .net import PlanNet

CLASS_WEIGHT = [.6, 2.2, 1.8, 1.2]  # background, door, window, wall


class Images:
    """A folder of name.jpg / name.png pairs with their true metres per pixel."""

    def __init__(self, root: Path, split: str):
        index = np.load(root / f"{split}.npz")
        self.names, self.mpp, self.folder = index["name"], index["mpp"], root / split
        self.real = "real" in index  # real drawings exist once each, so they are varied while loading

    def __len__(self):
        return len(self.names)

    def load(self, i: int, rng=None):
        image = cv2.imread(f"{self.folder}/{self.names[i]}.jpg", cv2.IMREAD_COLOR)[..., ::-1]
        label = cv2.imread(f"{self.folder}/{self.names[i]}.png", cv2.IMREAD_UNCHANGED)
        mpp = float(self.mpp[i])
        if rng is not None:
            if self.real:
                image, label, zoom = augment(image, label, rng)
                mpp /= zoom
            if rng.random() < .15:
                image = 255 - (255 - image.astype(np.int16)) * int(rng.integers(5, 11)) // 10
            if rng.random() < .1:
                image = np.repeat(image.mean(-1, keepdims=True), 3, -1)
        return np.ascontiguousarray(image, np.uint8), np.ascontiguousarray(label), mpp


def augment(image, label, rng):
    """Quarter turns, mirroring and zoom for real drawings, which are stored once each."""
    k = int(rng.integers(4))
    image, label = np.rot90(image, k), np.rot90(label, k)
    if rng.random() < .5:
        image, label = image[:, ::-1], label[:, ::-1]
    size = label.shape[0]
    zoom, page = float(rng.uniform(.6, 1.25)), [int(v) for v in np.median(image[:4], (0, 1))]
    room = size - size * zoom
    dx, dy = (float(rng.uniform(min(0, room), max(0, room))) for _ in range(2))
    m = np.float32([[zoom, 0, dx], [0, zoom, dy]])
    image = cv2.warpAffine(np.ascontiguousarray(image), m, (size, size), flags=cv2.INTER_AREA if zoom < 1 else cv2.INTER_LINEAR,
                           borderValue=page)
    label = cv2.warpAffine(np.ascontiguousarray(label), m, (size, size), flags=cv2.INTER_NEAREST, borderValue=0)
    return image, label, zoom


class Batches:
    """Decodes in threads (OpenCV releases the GIL) and keeps a few batches ready."""

    def __init__(self, sources, shares, batch, workers=8, ahead=6):
        self.sources, self.shares, self.batch = sources, np.array(shares) / sum(shares), batch
        self.pool = ThreadPoolExecutor(workers)
        self.ready, self.ahead, self.stop = [], ahead, False
        self.lock = threading.Condition()
        threading.Thread(target=self.fill, daemon=True).start()

    def fill(self):
        rng = np.random.default_rng(29)
        while not self.stop:
            picks = [(self.sources[s], int(rng.integers(len(self.sources[s]))), np.random.default_rng(rng.integers(1 << 62)))
                     for s in rng.choice(len(self.sources), self.batch, p=self.shares)]
            rows = list(self.pool.map(lambda p: p[0].load(p[1], p[2]), picks))
            item = collate(rows)
            with self.lock:
                self.lock.wait_for(lambda: len(self.ready) < self.ahead or self.stop)
                self.ready.append(item)
                self.lock.notify_all()

    def next(self):
        with self.lock:
            if not self.lock.wait_for(lambda: self.ready, timeout=120):
                raise RuntimeError("The image loader stopped.")
            item = self.ready.pop(0)
            self.lock.notify_all()
            return item


def collate(rows):
    return (torch.from_numpy(np.stack([r[0] for r in rows])).pin_memory(),
            torch.from_numpy(np.stack([r[1] for r in rows])).pin_memory(), torch.tensor([r[2] for r in rows]))


def to_device(batch, device):
    image, label, mpp = (t.to(device, non_blocking=True) for t in batch)
    # Contiguous on purpose: in the channels-last layout every step took twice as long.
    return image.permute(0, 3, 1, 2).contiguous().float() / 255, (label >> 4).long(), (label & 15).long(), mpp


def loss_of(net, batch, weight):
    image, boundary, rooms, mpp = batch
    b, r, s = net(image)
    b, r, s = b.float(), r.float(), s.float()
    # 15 marks pixels a dataset does not label.
    loss = F.cross_entropy(b, boundary, weight=weight, ignore_index=15)
    p = b.softmax(1)
    for c in (1, 2, 3):
        t = (boundary == c).float()
        loss = loss + .4 * (1 - (2 * (p[:, c] * t).sum() + 1) / (p[:, c].sum() + t.sum() + 1))
    loss = loss + .5 * F.cross_entropy(r, rooms, ignore_index=15)
    known = torch.isfinite(mpp)
    if known.any():
        error = s[known, 0] - mpp[known].log()
        spread = s[known, 1]
        # Laplace likelihood: the head also learns when it is unsure.
        loss = loss + .5 * (error.abs() * torch.exp(-spread) + spread + 2).mean()
    return loss


@torch.no_grad()
def evaluate(net, data: Images, device, limit=600, batch=16):
    net.eval()
    inter, union = torch.zeros(4, device=device), torch.zeros(4, device=device)
    right = total = 0
    errors, spreads = [], []
    order = np.random.default_rng(0).permutation(len(data))[:limit]
    with ThreadPoolExecutor(8) as pool:
        for i in range(0, len(order), batch):
            rows = list(pool.map(lambda k: data.load(int(k)), order[i:i + batch]))
            image, boundary, rooms, mpp = to_device(collate(rows), device)
            with torch.autocast("cuda", dtype=torch.float16, enabled=device == "cuda"):
                b, r, s = net(image)
            valid = boundary != 15
            guess = b.argmax(1)
            for c in range(4):
                inter[c] += ((guess == c) & (boundary == c) & valid).sum()
                union[c] += (((guess == c) | (boundary == c)) & valid).sum()
            named = (rooms > 0) & (rooms != 15)
            right += (r.argmax(1)[named] == rooms[named]).sum().item()
            total += named.sum().item()
            known = torch.isfinite(mpp)
            errors += (s[known, 0].float() - mpp[known].log()).tolist()
            spreads += s[known, 1].float().tolist()
    net.train()
    iou = (inter / union.clamp(min=1)).tolist()
    out = dict(iou=dict(zip(("background", "door", "window", "wall"), (round(v, 4) for v in iou))),
               room_accuracy=round(right / max(total, 1), 4), images=len(order))
    if errors:
        e = np.abs(np.expm1(np.abs(errors)))
        out.update(scale_error_median=round(float(np.median(e)), 4), scale_error_p90=round(float(np.percentile(e, 90)), 4),
                   scale_within_10=round(float((e < .1).mean()), 4), scale_bias=round(float(np.median(errors)), 4))
    return out


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--data", type=Path, default=Path(".aula/train/plans"))
    parser.add_argument("--real", type=Path)
    parser.add_argument("--real-share", type=float, default=.45)
    parser.add_argument("--init", type=Path)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--minutes", type=float, default=25)
    parser.add_argument("--batch", type=int, default=10)
    parser.add_argument("--lr", type=float, default=3e-4)
    args = parser.parse_args()
    # Leave cudnn.benchmark off: on Windows its search for algorithms ran for minutes without a step.
    device = "cuda"
    net = PlanNet(pretrained=args.init is None).to(device)
    if args.init:
        net.load_state_dict(torch.load(args.init, map_location=device, weights_only=True)["net"])
    sources, shares = [Images(args.data, "train")], [1.]
    held = {"rendered": Images(args.data, "val")}
    if args.real:
        sources.append(Images(args.real, "train"))
        shares = [1 - args.real_share, args.real_share]
        held["cubicasa"] = Images(args.real, "val")
    encoder = [p for n, p in net.named_parameters() if n.startswith(("stem", "stages"))]
    rest = [p for n, p in net.named_parameters() if not n.startswith(("stem", "stages"))]
    optimizer = torch.optim.AdamW([dict(params=encoder, lr=args.lr / 2), dict(params=rest, lr=args.lr)], weight_decay=1e-2)
    base = [g["lr"] for g in optimizer.param_groups]
    scaler = torch.amp.GradScaler("cuda")
    average = torch.optim.swa_utils.AveragedModel(net, multi_avg_fn=torch.optim.swa_utils.get_ema_multi_avg_fn(.998),
                                                  use_buffers=True)
    weight = torch.tensor(CLASS_WEIGHT, device=device)
    batches = Batches(sources, shares, args.batch)
    started, step, running, last = time.time(), 0, 0., time.time()
    history = []
    while (done := (time.time() - started) / 60 / args.minutes) < 1:
        rate = min(1, step / 300) * (.5 + .5 * math.cos(math.pi * done))
        for group, lr in zip(optimizer.param_groups, base):
            group["lr"] = lr * max(rate, .01)
        batch = to_device(batches.next(), device)
        with torch.autocast("cuda", dtype=torch.float16):
            loss = loss_of(net, batch, weight)
        optimizer.zero_grad(set_to_none=True)
        scaler.scale(loss).backward()
        scaler.unscale_(optimizer)
        torch.nn.utils.clip_grad_norm_(net.parameters(), 5.)
        scaler.step(optimizer)
        scaler.update()
        average.update_parameters(net)
        step += 1
        running += loss.item() if step % 20 == 0 else 0
        if step % 200 == 0:
            speed = 200 * args.batch / (time.time() - last)
            print(f"step {step} {done:.0%} loss {running / 10:.3f} {speed:.0f} images/s", flush=True)
            running, last = 0., time.time()
        if step % 2000 == 0:
            report = {k: evaluate(average.module, d, device, 300) for k, d in held.items()}
            history.append(dict(step=step, **report))
            print(json.dumps(report), flush=True)
            torch.save(dict(net=average.module.state_dict()), args.out)
    batches.stop = True
    report = {k: evaluate(average.module, d, device, 1500) for k, d in held.items()}
    torch.save(dict(net=average.module.state_dict()), args.out)
    args.out.with_suffix(".json").write_text(json.dumps(dict(steps=step, final=report, history=history), indent=2))
    print("FINAL", json.dumps(report), flush=True)


if __name__ == "__main__":
    main()
