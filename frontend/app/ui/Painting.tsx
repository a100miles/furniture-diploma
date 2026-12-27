import { useEffect, useRef, useState } from "react";
import "./painting.css";

// Painted by scripts/paint-room.py. flow holds when paint (red) and pencil (blue) reach each
// point, and the pencil itself (green).
const SHEETS = ["/loading/room.webp", "/loading/flow.webp"];
const DRY = "/loading/dry.webp";
const PAINTING_MS = 1500;

let sheets: Promise<HTMLImageElement[]> | undefined;
/** Fetch the painting early, so that it can start the moment it is needed. */
export function preparePainting() {
  sheets ??= Promise.all(SHEETS.map(async src => {
    const image = new Image();
    image.src = src;
    await image.decode();
    return image;
  }));
  sheets.catch(() => { sheets = undefined; });
  return sheets;
}

const VERTEX = `attribute vec2 at; varying vec2 uv;
void main() { uv = vec2(at.x, 1. - at.y); gl_Position = vec4(at * 2. - 1., 0., 1.); }`;

// Fresh paint is darker, with pigment pushed to the wet front, and lightens as it dries.
// The result is multiplied onto the page, so white is bare paper.
const FRAGMENT = `precision mediump float;
uniform sampler2D room, flow; uniform float time; varying vec2 uv;
void main() {
  // Compression leaves bare paper a shade below white, which would show as a faint box.
  vec3 paint = min(texture2D(room, uv).rgb * 1.016, 1.), f = texture2D(flow, uv).rgb;
  float age = time - .16 - f.r * .74;
  float cover = smoothstep(0., .045, age);
  float wet = exp(-max(age, 0.) * 9.);
  vec3 colour = mix(vec3(1.), pow(paint, vec3(1. + .8 * wet)), cover);
  float pencil = max(0., f.g - .02) * .82 * smoothstep(0., .03, time - f.b * .62);
  gl_FragColor = vec4(mix(colour, colour * vec3(.24, .225, .235), pencil), 1.);
}`;

/** Draws the sheet at a time from 0 to 1. Returns null where WebGL is missing. */
function easel(canvas: HTMLCanvasElement, images: HTMLImageElement[]) {
  const gl = canvas.getContext("webgl", { alpha: false, antialias: false, depth: false });
  if (!gl) return null;
  canvas.width = images[0].naturalWidth;
  canvas.height = images[0].naturalHeight;
  gl.viewport(0, 0, canvas.width, canvas.height);
  const program = gl.createProgram()!;
  for (const [type, source] of [[gl.VERTEX_SHADER, VERTEX], [gl.FRAGMENT_SHADER, FRAGMENT]] as const) {
    const shader = gl.createShader(type)!;
    gl.shaderSource(shader, source);
    gl.compileShader(shader);
    gl.attachShader(program, shader);
  }
  gl.linkProgram(program);
  if (!gl.getProgramParameter(program, gl.LINK_STATUS)) return null;
  gl.useProgram(program);
  gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer());
  gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([0, 0, 1, 0, 0, 1, 1, 1]), gl.STATIC_DRAW);
  const at = gl.getAttribLocation(program, "at");
  gl.enableVertexAttribArray(at);
  gl.vertexAttribPointer(at, 2, gl.FLOAT, false, 0, 0);
  images.forEach((image, unit) => {
    gl.activeTexture(gl.TEXTURE0 + unit);
    gl.bindTexture(gl.TEXTURE_2D, gl.createTexture());
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGB, gl.RGB, gl.UNSIGNED_BYTE, image);
    for (const [key, value] of [[gl.TEXTURE_MIN_FILTER, gl.LINEAR], [gl.TEXTURE_MAG_FILTER, gl.LINEAR],
      [gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE], [gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE]])
      gl.texParameteri(gl.TEXTURE_2D, key, value);
    gl.uniform1i(gl.getUniformLocation(program, unit ? "flow" : "room"), unit);
  });
  const time = gl.getUniformLocation(program, "time");
  return {
    draw(t: number) { gl.uniform1f(time, t); gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4); },
    clear() { gl.getExtension("WEBGL_lose_context")?.loseContext(); },
  };
}

type Props = { label: string; still?: boolean; onPainted?: () => void };

/** A watercolour of a room that paints itself while something loads. still shows it finished. */
export function Painting({ label, still = matchMedia("(prefers-reduced-motion: reduce)").matches, onPainted }: Props) {
  const holder = useRef<HTMLDivElement>(null);
  const painted = useRef(onPainted);
  painted.current = onPainted;
  const [plain, setPlain] = useState(still);

  useEffect(() => {
    if (still) return painted.current?.();
    let frame = 0, alive = true, tools: ReturnType<typeof easel> = null;
    // Made here rather than in JSX: a canvas cannot be used again once its context is released.
    const canvas = document.createElement("canvas");
    preparePainting().then(images => {
      if (!alive) return;
      tools = easel(canvas, images);
      if (!tools) { setPlain(true); painted.current?.(); return; }
      holder.current?.append(canvas);
      let start: number | undefined;
      const paint = (now: number) => {
        start ??= now;
        const t = Math.min(1, (now - start) / PAINTING_MS);
        tools?.draw(t < 1 ? t : 2);
        if (t < 1) frame = requestAnimationFrame(paint);
        else painted.current?.();
      };
      frame = requestAnimationFrame(paint);
    }).catch(() => { if (alive) painted.current?.(); });
    return () => { alive = false; cancelAnimationFrame(frame); tools?.clear(); canvas.remove(); };
  }, [still]);

  return <div className="painting" data-still={still} role="status">
    <div className="painting-sheet" ref={holder} aria-hidden="true">{plain && <img src={DRY} alt="" />}</div>
    <p>{label}</p>
  </div>;
}
