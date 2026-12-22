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

/** Translucent layers of sky, distant hills and foliage behind the glass. */
export function treeline() {
  let seed = 42;
  const random = () => (seed = seed * 16807 % 2147483647) / 2147483647;
  return paint(512, ctx => {
    const sky = ctx.createLinearGradient(0, 0, 0, .88);
    sky.addColorStop(0, "#83bbdd");
    sky.addColorStop(.68, "#fbfaeb");
    sky.addColorStop(1, "#c7d5a5");
    ctx.fillStyle = sky;
    ctx.fillRect(0, 0, 1, 1);
    for (const [i, hue] of ["#fffdf2", "#89aeb7", "#6c927f", "#89a252", "#466d60"].entries()) {
      ctx.fillStyle = hue;
      for (let j = 0; j < 240; j++) {
        const x = random();
        const y = (i ? .4 + i * .13 : .22) + Math.sin(x * 7 + i * 3) * .08 + random() * .12;
        ctx.globalAlpha = .08 + random() * .23;
        ctx.beginPath();
        ctx.ellipse(x, y, .025 + random() * (i < 2 ? .16 : .05), .01 + random() * (.025 + i * .02), 0, 0, 2 * Math.PI);
        ctx.fill();
      }
    }
  });
}

export function contactShadow() {
  return paint(256, ctx => {
    ctx.filter = "blur(10px)";
    ctx.fillStyle = "#372b1c55";
    ctx.fillRect(.11, .11, .78, .78);
  });
}
