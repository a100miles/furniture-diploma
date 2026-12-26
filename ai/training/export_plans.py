"""Export the trained floor plan network to ONNX and check it against PyTorch.

    python -m ai.training.export_plans .aula/train/plan_net.pt .aula/plan/plan_net.onnx
"""
import argparse
from pathlib import Path

import numpy as np
import torch

from .net import PlanNet


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("weights", type=Path)
    parser.add_argument("out", type=Path)
    args = parser.parse_args()
    net = PlanNet()
    net.load_state_dict(torch.load(args.weights, map_location="cpu", weights_only=True)["net"])
    net.eval()
    args.out.parent.mkdir(parents=True, exist_ok=True)
    image = torch.rand(1, 3, 512, 512)
    torch.onnx.export(net, (image,), str(args.out), input_names=["image"], output_names=["boundary", "rooms", "scale"],
                      opset_version=17, dynamo=False)

    import onnxruntime as ort
    session = ort.InferenceSession(str(args.out), providers=["CPUExecutionProvider"])
    with torch.no_grad():
        expected = net(image)
    found = session.run(["boundary", "rooms", "scale"], {"image": image.numpy()})
    worst = max(float(np.abs(a.numpy() - b).max()) for a, b in zip(expected, found))
    if worst > 1e-2:
        raise SystemExit(f"ONNX differs from PyTorch by {worst:.4f}.")
    print(f"{args.out}: {args.out.stat().st_size / 1e6:.0f} MB, largest difference {worst:.1e}")


if __name__ == "__main__":
    main()
