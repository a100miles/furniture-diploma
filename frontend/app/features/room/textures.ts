import { CanvasTexture, SRGBColorSpace } from "three";

function paint(size: number, draw: (ctx: CanvasRenderingContext2D) => void) {
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = size;
  const ctx = canvas.getContext("2d")!;
  ctx.scale(size, size);
  draw(ctx);
  const texture = new CanvasTexture(canvas);
  texture.colorSpace = SRGBColorSpace;
  texture.anisotropy = 4;
  return texture;
}

export function contactShadow() {
  return paint(256, ctx => {
    ctx.filter = "blur(10px)";
    ctx.fillStyle = "#372b1c55";
    ctx.fillRect(.11, .11, .78, .78);
  });
}
