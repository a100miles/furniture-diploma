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

// Deterministic grain so the boards stay still while editing or turning the camera.
export function oakFloor(width: number, length: number) {
  let seed = 743;
  const random = () => (seed = seed * 16807 % 2147483647) / 2147483647;
  return paint(1024, ctx => {
    ctx.fillStyle = "#ba9975";
    ctx.fillRect(0, 0, 1, 1);
    const rows = Math.min(90, Math.round(length / .2));
    const plank = 1.8 / Math.min(20, width);
    for (let i = 0; i < rows; i++) {
      const y = i / rows;
      for (let x = -random() * plank; x < 1; x += plank) {
        ctx.fillStyle = `hsl(33 42% ${74 + random() * 8}%)`;
        ctx.fillRect(x, y, plank - .001, 1 / rows - .001);
        for (let k = 0; k < 75; k++) {
          ctx.fillStyle = random() > .5 ? "#fff2d933" : "#915e2d20";
          ctx.fillRect(x + random() * plank * .5, y + random() / rows, random() * plank * .5, .0008);
        }
      }
    }
    for (const [dx, dy] of [[.09, 0], [0, .09]]) {
      const shadow = ctx.createLinearGradient(0, 0, dx, dy);
      shadow.addColorStop(0, "#47342155");
      shadow.addColorStop(.27, "#47342118");
      shadow.addColorStop(1, "#47342100");
      ctx.fillStyle = shadow;
      ctx.fillRect(0, 0, 1, 1);
    }
    // Afternoon light from the two panes of the sample window.
    ctx.save();
    ctx.transform(1, .24, 0, 1, .13, .19);
    ctx.fillStyle = "#fff9dd90";
    ctx.filter = "blur(6px)";
    for (const y of [0, .26]) {
      ctx.fillRect(0, y, .34, .24);
      ctx.fillRect(.36, y, .12, .24);
    }
    ctx.restore();
  });
}

export function contactShadow() {
  return paint(256, ctx => {
    ctx.filter = "blur(10px)";
    ctx.fillStyle = "#372b1c55";
    ctx.fillRect(.11, .11, .78, .78);
  });
}
