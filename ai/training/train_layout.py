"""Train the placement model: which legal position would a designer choose?

    python -m ai.training.rooms                                    # rooms from SpatialLM-Dataset
    cd core && for s in train val test: go run ./cmd/layoutmodel samples -rooms ../.aula/train/rooms/$s.jsonl \
        -out ../.aula/train/$s.bin
    python -m ai.training.train_layout

A small network scores each legal position of a piece. It is trained with a softmax over the positions
of one decision, so it learns to rank them. The weights are written as JSON into the Go solver, which
computes the same features; core/cmd/layoutmodel judge measures the result on unseen flats.
"""
import argparse
import json
from pathlib import Path

import numpy as np
import torch
from torch import nn

GO = Path(__file__).resolve().parents[2] / "core/internal/arrange/data/placement_model.json"
CATEGORIES = ["bed", "sofa", "wardrobe", "desk", "tv_stand", "bookshelf", "nightstand", "coffee_table", "armchair", "office_chair"]
# Seen in a mirror, left and right swap and everything lateral changes sign (see describe in model.go).
LEFT, RIGHT = 5, 6
LATERAL = [11, 15] + [18 + 6 * j + k for j in range(10) for k in (2, 5)]


def read(path: Path):
    features, k, count = np.fromfile(path, "<i4", 3)
    row = np.dtype([("category", "<i4"), ("target", "<f4", (k,)), ("x", "<f4", (k, features))])
    data = np.memmap(path, row, "r", offset=12, shape=(count,))
    return (torch.from_numpy(np.array(data["x"], np.float32)), torch.from_numpy(np.array(data["target"])),
            torch.from_numpy(np.array(data["category"], np.int64)))


def network(features: int) -> nn.Sequential:
    return nn.Sequential(nn.Linear(features, 128), nn.ReLU(), nn.Linear(128, 64), nn.ReLU(), nn.Linear(64, 1))


def loss_of(net, x, target, weight):
    score = net(x).squeeze(-1).masked_fill(target < 0, -1e4)
    return (-(target.clamp(min=0) * score.log_softmax(1)).sum(1) * weight).sum() / weight.sum()


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--data", type=Path, default=Path(".aula/train"))
    parser.add_argument("--rooms", type=Path, default=Path(".aula/spatiallm/SOURCE.json"))
    parser.add_argument("--out", type=Path, default=GO)
    parser.add_argument("--epochs", type=int, default=40)
    args = parser.parse_args()
    torch.manual_seed(29)
    device = "cuda" if torch.cuda.is_available() else "cpu"
    x, target, category = (t.to(device) for t in read(args.data / "train.bin"))
    vx, vt, vc = (t.to(device) for t in read(args.data / "val.bin"))
    rows = x[:20000].reshape(-1, x.shape[-1])[(target[:20000] >= 0).reshape(-1)]
    mean, scale = rows.mean(0), 1 / rows.std(0).clamp(min=.05)
    # Rare pieces such as armchairs should not be drowned out by nightstands.
    share = torch.bincount(category, minlength=10).float().clamp(min=1)
    balance = (share.max() / share).sqrt()
    flip = torch.ones(x.shape[-1], device=device)
    flip[LATERAL] = -1
    swap = torch.arange(x.shape[-1], device=device)
    swap[[LEFT, RIGHT]] = swap[[RIGHT, LEFT]]
    net = network(x.shape[-1]).to(device)
    batch, steps = 256, args.epochs * (len(x) // 256)
    optimizer = torch.optim.AdamW(net.parameters(), lr=2e-3, weight_decay=1e-2)
    schedule = torch.optim.lr_scheduler.OneCycleLR(optimizer, 2e-3, total_steps=steps)
    best = (float("inf"), None)
    for epoch in range(args.epochs):
        order, total = torch.randperm(len(x), device=device), 0.
        for i in range(len(x) // batch):
            pick = order[i * batch:(i + 1) * batch]
            bx = x[pick]
            mirrored = torch.rand(batch, device=device) < .5
            bx = torch.where(mirrored[:, None, None], bx[..., swap] * flip, bx)
            loss = loss_of(net, (bx - mean) * scale, target[pick], balance[category[pick]])
            optimizer.zero_grad()
            loss.backward()
            optimizer.step()
            schedule.step()
            total += loss.item()
        with torch.no_grad():
            held = loss_of(net, (vx - mean) * scale, vt, balance[vc]).item()
        if held < best[0]:
            best = (held, {k: v.detach().cpu().clone() for k, v in net.state_dict().items()})
        if epoch % 5 == 4:
            print(f"epoch {epoch + 1} train {total / (len(x) // batch):.3f} val {held:.3f} best {best[0]:.3f}", flush=True)
    net.load_state_dict(best[1])
    source = json.loads(args.rooms.read_text(encoding="utf8"))
    tidy = lambda t: [round(float(v), 5) for v in t]  # noqa: E731
    layers = [dict(w=[tidy(r) for r in m.weight.detach().cpu()], b=tidy(m.bias.detach().cpu()))
              for m in net if isinstance(m, nn.Linear)]
    args.out.write_text(json.dumps(dict(
        source=source["dataset"], license="Trained on SpatialLM-Dataset (Manycore Research), CC BY-NC 4.0: non-commercial use",
        decisions=len(x), val_loss=round(best[0], 4), mean=tidy(mean), scale=tidy(scale), layers=layers),
        separators=(",", ":")) + "\n", encoding="utf8")
    print(f"wrote {args.out} ({args.out.stat().st_size / 1024:.0f} KB), val loss {best[0]:.3f}")


if __name__ == "__main__":
    main()
