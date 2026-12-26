"""The floor plan network: a ResNet-34 U-Net with three heads.

boundary  background, door, window, wall
rooms     outside plus the eight room types of ai/floorplan.py
scale     log(metres per input pixel) and its uncertainty, learned from plans of known size
"""
import torch
from torch import nn
from torch.nn import functional as F
from torchvision.models import ResNet34_Weights, resnet34

# Metres per pixel of a 512 px input are around 0.03; the head predicts the log ratio to that.
SCALE_CENTRE = -3.5


class Up(nn.Module):
    def __init__(self, deep, skip, out):
        super().__init__()
        self.body = nn.Sequential(
            nn.Conv2d(deep + skip, out, 3, padding=1, bias=False), nn.BatchNorm2d(out), nn.ReLU(inplace=True),
            nn.Conv2d(out, out, 3, padding=1, bias=False), nn.BatchNorm2d(out), nn.ReLU(inplace=True))

    def forward(self, x, skip):
        return self.body(torch.cat([F.interpolate(x, scale_factor=2., mode="nearest"), skip], 1))


class PlanNet(nn.Module):
    def __init__(self, pretrained=False):
        super().__init__()
        net = resnet34(weights=ResNet34_Weights.IMAGENET1K_V1 if pretrained else None)
        self.stem = nn.Sequential(net.conv1, net.bn1, net.relu)
        self.pool = net.maxpool
        self.stages = nn.ModuleList([net.layer1, net.layer2, net.layer3, net.layer4])
        self.fine = nn.Sequential(nn.Conv2d(3, 24, 3, padding=1, bias=False), nn.BatchNorm2d(24), nn.ReLU(inplace=True))
        self.ups = nn.ModuleList([Up(512, 256, 256), Up(256, 128, 128), Up(128, 64, 96), Up(96, 64, 64), Up(64, 24, 32)])
        self.boundary = nn.Conv2d(32, 4, 1)
        self.rooms = nn.Conv2d(32, 9, 1)
        # The size of doors, fixtures and rooms carries the scale, so read the 1/8 decoder level
        # as well as the deepest one, averaged over the drawing rather than the empty page.
        self.scale = nn.Sequential(nn.Linear(512 + 128, 256), nn.ReLU(inplace=True), nn.Dropout(.2), nn.Linear(256, 2))
        self.register_buffer("mean", torch.tensor([.485, .456, .406]).view(1, 3, 1, 1))
        self.register_buffer("std", torch.tensor([.229, .224, .225]).view(1, 3, 1, 1))

    def forward(self, image):
        x = (image - self.mean) / self.std
        skips = [self.fine(x)]
        x = self.stem(x)
        skips.append(x)
        x = self.pool(x)
        for stage in self.stages:
            x = stage(x)
            skips.append(x)
        deep = skips.pop()
        middle = None
        for i, up in enumerate(self.ups):
            x = up(x, skips.pop())
            if i == 1:
                middle = x
        boundary = self.boundary(x)
        inside = 1 - boundary.detach().softmax(1)[:, :1]  # walls, doors and windows
        weight = F.adaptive_avg_pool2d(inside, middle.shape[-2:]) + 1e-3
        read = (middle * weight).sum((2, 3)) / weight.sum((2, 3))
        weight = F.adaptive_avg_pool2d(inside, deep.shape[-2:]) + 1e-3
        read = torch.cat([read, (deep * weight).sum((2, 3)) / weight.sum((2, 3))], 1)
        scale = self.scale(read)
        return boundary, self.rooms(x), torch.stack([scale[:, 0] + SCALE_CENTRE, scale[:, 1].clamp(-5, 2)], 1)
