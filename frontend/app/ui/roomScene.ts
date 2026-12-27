import { clouds } from "./clouds";

// The example room of the main page. Every piece of furniture is a picture of its own, with its own shadow,
// so it can be sketched, painted in and taken away again. Painted by scripts/paint-example.py.
const files = import.meta.glob<string>("../assets/room/*.webp", { eager: true, query: "?url", import: "default" });

/** The size of the room picture. Everything here is measured in its pixels. */
const ROOM = { width: 3104, height: 1728 };
/** Left of this line is only bare wall: room for text on wide screens. */
const WALL = 800;
/** Where each piece lies, from the back of the room to the front: left, top, width, height. */
const BOXES = {
  shelf: [1365, 571, 536, 697], side: [1770, 884, 604, 407], home: [1174, 162, 1477, 1544],
  chair: [2207, 1054, 853, 620], sofa: [509, 934, 1231, 794], table: [1488, 1177, 554, 331],
} as const;
export type Piece = keyof typeof BOXES;
/** How near a piece stands. Near ones move more when you look around, which gives the flat pictures depth. */
const NEAR: Record<Piece, number> = { home: .08, shelf: .3, side: .34, chair: .85, sofa: .8, table: 1 };
/** How far the nearest piece moves, in pixels of the picture. */
const LEAN = 20;
export const pieces = Object.keys(BOXES) as Piece[];
/** The empty room as an architect would pencil it: walls and ceiling, then windows, then floor boards. The two edges
 * of the ceiling start far above the picture, where the meadow of the first screen runs out. */
export const pencilled = ("M-14 -438Q770 6 1536 430M1516 425Q2232 377 2713 341M3130 -308Q2912 22 2699 352M2707 333Q2702 393 2694 475M1525 417Q1528 848 1527 1222"
  + "M305 1731Q808 1512 1548 1197M1519 1204Q2155 1232 2700 1255M134 1730Q703 1507 1151 1330M1555 1182Q2191 1208 2642 1227M2690 1250Q2872 1460 3113 1730"
  + "M2693 1228Q2895 1441 3109 1667M3056 65Q3057 610 3057 1299M3032 270Q3029 711 3033 1189M2960 300Q2953 764 2961 1169M2983 1151Q2985 786 2983 321"
  + "M2929 362Q2927 774 2930 1152M2693 467Q2696 770 2694 1077M2372 1074Q2371 708 2375 457M2758 1068Q2759 823 2757 481M2391 487Q2393 751 2393 1069"
  + "M2665 496Q2669 752 2666 1055M2734 505Q2733 763 2734 1055M2406 505Q2406 798 2405 1057M2682 466Q2823 309 3030 80M2694 477Q2836 328 3039 117"
  + "M3050 1331Q2851 1199 2702 1096M2743 489Q2913 340 3043 223M2369 1085Q2554 1089 2714 1092M2740 1056Q2914 1144 3039 1210M2702 460Q2566 466 2366 477"
  + "M2690 1069Q2498 1066 2366 1063M3030 1231Q2909 1163 2745 1074M2389 502Q2551 493 2698 487M3001 232Q2909 317 2791 425M2402 1046Q2519 1047 2675 1051"
  + "M2396 521Q2554 515 2669 509M2817 1151Q2926 1219 3043 1292M1551 1425Q1323 1585 1110 1734M1256 1496Q1059 1611 839 1737M1718 1428Q1556 1578 1375 1740"
  + "M1322 1509Q1150 1622 976 1733M2719 1735Q2637 1544 2566 1384M2323 1356Q2323 1529 2318 1739M2582 1737Q2529 1541 2481 1380M2849 1733Q2774 1606 2668 1426"
  + "M2451 1731Q2429 1566 2406 1402M917 1579Q778 1649 621 1733M2980 1731Q2893 1611 2803 1491M1940 1481Q1862 1605 1780 1737M2229 1450Q2208 1577 2183 1733"
  + "M1251 1732Q1370 1634 1461 1564M1808 1527Q1729 1627 1647 1733M761 1704Q876 1642 997 1578").match(/M[^M]+/g)!;

const VERTEX = `#version 300 es
in vec2 corner; uniform vec4 box, view; out vec2 uv, at;
void main() {
  uv = corner; at = box.xy + corner * box.zw;
  vec2 p = (at - view.xy) / view.zw * 2. - 1.;
  gl_Position = vec4(p.x, -p.y, 0., 1.);
}`;

// Ink first, then wet colour that runs out over the paper, darkest at its edge, and dries under the lines.
const FRAGMENT = `#version 300 es
precision highp float;
uniform sampler2D image, clouds, flow; uniform vec4 box, view;
uniform vec2 start; uniform float reach, paint, pencil, glow, edge, lamp; uniform bool room, night;
in vec2 uv, at; out vec4 colour;
/** Every picture holds two sheets: the paint above, the ink below it. */
vec4 sheet(vec2 p, float which) { return texture(image, vec2(p.x, (clamp(p.y, .002, .998) + which) * .5), -.4); }
/** 1 behind the glass of a window: its left and right side, its upper corners, its lower corners. */
float pane(vec2 sides, vec2 top, vec2 low) {
  float t = (at.x - sides.x) / (sides.y - sides.x);
  return step(0., t) * step(t, 1.) * smoothstep(-2., 2., at.y - mix(top.x, top.y, t)) * smoothstep(-2., 2., mix(low.x, low.y, t) - at.y);
}
/** The same room after dark: the moon looks in through the windows, and the paper lamp lights the rest once it hangs. */
vec3 evening(vec3 c) {
  float far = distance(at, vec2(1949., 536.)), near = distance(at * vec2(1., 1.25), vec2(2620., 1180.));
  vec3 moon = vec3(.15, .205, .28) + vec3(.19, .26, .34) * exp(-near * near / 7.4e5);
  vec3 warm = lamp * (vec3(1.02, .75, .46) / (1. + far * far / 4.4e5) + vec3(.13, .085, .045));
  vec3 shine = moon + warm;
  if (room) shine = mix(shine, vec3(.07, .115, .18), max(pane(vec2(2408., 2666.), vec2(519., 508.), vec2(1042., 1047.)),
    max(pane(vec2(2757., 2931.), vec2(488., 340.), vec2(1060., 1143.)), pane(vec2(2973., 3034.), vec2(325., 282.), vec2(1148., 1172.)))));
  else shine = mix(shine, vec3(1.34, 1.13, .82), lamp * smoothstep(110., 98., far));
  // Little light, little colour.
  return mix(c, vec3(dot(c, vec3(.3, .59, .11))), .4 * (1. - min(warm.r * 1.6, 1.))) * shine;
}
void main() {
  vec3 big = texture(clouds, at / 1310.).rgb, small = texture(clouds, at / 370. + .37).rgb;
  float ink = sheet(uv, 1.).a, cover = 1., wet = 0., rim = 0.;
  if (paint < 1.) {
    float when;
    if (room) {
      // From the garden behind the windows to the wall on the left, and last to the edges of the sheet.
      vec2 side = min(at - view.xy, view.xy + view.zw - at);
      float bare = 1. - smoothstep(24., 84., min(side.x, side.y) - big.g * 130. - small.r * 56.);
      when = clamp(texture(flow, uv).r * .74 + (big.r - .5) * .22 + (small.b - .5) * .12 + (texture(clouds, at / 143. + .71).g - .5) * .03 + .12, 0., .94) + bare * .3;
      ink *= smoothstep(0., .1, pencil * 1.2 - uv.y * .8 - big.b * .3);
    } else {
      when = .9 * clamp(distance(at, start) / reach * .66 + (big.r - .5) * .5 + (small.b - .5) * .14 + .1, 0., 1.);
      ink *= smoothstep(0., .1, pencil * 1.3 - uv.x * .75 - uv.y * .25 - (big.b - .5) * .4);
    }
    float age = paint * (room ? 1.7 : 1.4) - when;
    cover = smoothstep(0., .03, age);
    wet = exp(-max(age, 0.) * 9.);
    rim = exp(-max(age, 0.) * 55.);
  }
  // Where the picture stands on the page, its paint ends in a brush edge, and the lines run out on the paper.
  if (edge > 0.) {
    float below = (at.y - view.y) / edge - texture(clouds, vec2(at.x / 3600., .37)).r * 1.2 - small.g * .2 + .15;
    cover *= smoothstep(0., .05, below);
    rim = max(rim, .7 * exp(-max(below, 0.) * 14.));
    ink *= smoothstep(-.5, .1, below);
  }
  colour = sheet(uv + (small.rg - .5) * 60. * wet / box.zw, 0.);
  colour.rgb *= mix(vec3(1.), colour.rgb / max(colour.a, .01), .5 * wet + .34 * rim);
  colour *= cover;
  vec3 line = vec3(.2, .15, .12);
  // On dark paper the drawing is made with chalk, until the paint covers it.
  if (night) { colour.rgb = evening(colour.rgb); line = mix(vec3(.8, .82, .8), evening(line), colour.a); }
  colour = mix(colour, vec4(line, 1.), ink);
  colour.rgb *= 1. + glow * .07;
}`;

/** How far a value may move in one millisecond, up and down. */
const PACE = { paint: [1 / 2300, 1 / 750], pencil: [1 / 650, 1 / 260], glow: [1 / 180, 1 / 260] } as const;
type State = Record<keyof typeof PACE, number> & { goal: Record<keyof typeof PACE, number> };
type Layer = { box: readonly number[]; image: ImageBitmap; texture: WebGLTexture | null; body: Uint8ClampedArray; state: State };
const MASK = 12;                                          // hit areas are this many times smaller than the picture

/** What the camera sees, and how far the empty room is drawn and painted. close: only a part of the room fits.
 * below: the canvas starts below something else on the page. */
type View = { x: number; y: number; scale: number; width: number; height: number; close: boolean; below: boolean; drawn: number; painted: number };
export type Scene = ReturnType<typeof createScene>;

/** Draws the room into a canvas. still: everything changes at once, for people who asked for less motion.
 * moved is called when the view has changed. */
export function createScene(canvas: HTMLCanvasElement, still: boolean, moved: (view: View) => void) {
  let gl: WebGL2RenderingContext | null = null, flat: CanvasRenderingContext2D | null = null;
  const layers = new Map<Piece | "room", Layer>();
  const view: View = { x: WALL, y: 0, scale: 1, width: 0, height: 0, close: false, below: false, drawn: 0, painted: 0 };
  /** Where the drawing and the painting of the empty room are heading. */
  const aim = { drawn: +still, painted: +still };
  /** When the paint reaches a point of the empty room. */
  let flow: ImageBitmap | undefined;
  let gone = false, frame = 0, last = 0, focus = ROOM.width, night = false;
  const uniforms: Record<string, WebGLUniformLocation | null> = {};
  /** Where the visitor looks from, -1 to 1 across and down, and where they are heading. */
  const eye = { x: 0, y: 0, toX: 0, toY: 0 };

  async function prepare(gl: WebGL2RenderingContext) {
    const program = gl.createProgram()!;
    for (const [type, source] of [[gl.VERTEX_SHADER, VERTEX], [gl.FRAGMENT_SHADER, FRAGMENT]] as const) {
      const shader = gl.createShader(type)!;
      gl.shaderSource(shader, source);
      gl.compileShader(shader);
      gl.attachShader(program, shader);
    }
    gl.linkProgram(program);
    // Wait for the graphics driver without holding up the page.
    const waiting = gl.getExtension("KHR_parallel_shader_compile");
    while (waiting && !gone && !gl.getProgramParameter(program, waiting.COMPLETION_STATUS_KHR)) await new Promise(requestAnimationFrame);
    if (!gl.getProgramParameter(program, gl.LINK_STATUS)) console.error(gl.getProgramInfoLog(program));
    gl.useProgram(program);
    gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer());
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([0, 0, 1, 0, 0, 1, 1, 1]), gl.STATIC_DRAW);
    const corner = gl.getAttribLocation(program, "corner");
    gl.enableVertexAttribArray(corner);
    gl.vertexAttribPointer(corner, 2, gl.FLOAT, false, 0, 0);
    for (const name of ["image", "clouds", "flow", "box", "view", "start", "reach", "paint", "pencil", "glow", "edge", "room", "night", "lamp"])
      uniforms[name] = gl.getUniformLocation(program, name);
    gl.uniform1i(uniforms.clouds, 1);
    gl.uniform1i(uniforms.flow, 2);
    gl.activeTexture(gl.TEXTURE1);
    gl.bindTexture(gl.TEXTURE_2D, gl.createTexture());
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, 256, 256, 0, gl.RGBA, gl.UNSIGNED_BYTE, clouds());
    gl.generateMipmap(gl.TEXTURE_2D);
    gl.activeTexture(gl.TEXTURE0);
    gl.enable(gl.BLEND);
    gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA);
  }

  /** The pictures take turns on the first unit; clouds and flow stay on units of their own. */
  function upload(gl: WebGL2RenderingContext, image: ImageBitmap, unit = 0) {
    const texture = gl.createTexture();
    gl.activeTexture(gl.TEXTURE0 + unit);
    gl.bindTexture(gl.TEXTURE_2D, texture);
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, image);
    gl.generateMipmap(gl.TEXTURE_2D);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
    return texture;
  }

  // A computer that wakes from sleep may have dropped everything the graphics card held.
  canvas.addEventListener("webglcontextlost", event => event.preventDefault());
  canvas.addEventListener("webglcontextrestored", async () => {
    if (gone || !gl) return;
    await prepare(gl);
    if (flow) upload(gl, flow, 2);
    for (const layer of layers.values()) layer.texture = upload(gl, layer.image);
    wake();
  });

  const picture = async (name: string) => createImageBitmap(await (await fetch(files[`../assets/room/${name}.webp`])).blob(), { premultiplyAlpha: "premultiply" });
  async function load(name: Piece | "room") {
    const [image, order] = await Promise.all([picture(name + (canvas.width < 1700 ? "-small" : "")), name === "room" && !still ? picture("flow") : undefined]);
    if (gone) { image.close(); order?.close(); return; }
    if (order) { flow = order; if (gl) upload(gl, flow, 2); }
    const box = name === "room" ? [0, 0, ROOM.width, ROOM.height] : BOXES[name];
    const layer: Layer = { box, image, texture: gl && upload(gl, image), body: new Uint8ClampedArray(), state: { paint: 0, pencil: 0, glow: 0, goal: { paint: 0, pencil: 0, glow: 0 } } };
    if (name !== "room") {
      const width = Math.ceil(box[2] / MASK), height = Math.ceil(box[3] / MASK);
      const sheet = Object.assign(document.createElement("canvas"), { width, height }).getContext("2d", { willReadFrequently: true });
      sheet?.drawImage(image, 0, 0, image.width, image.height / 2, 0, 0, width, height);
      layer.body = sheet?.getImageData(0, 0, width, height).data ?? layer.body;
      Object.assign(layer.state.goal, wanted.get(name));
      if (still) Object.assign(layer.state, layer.state.goal);
    }
    layers.set(name, layer);
    wake();
  }
  const wanted = new Map<Piece, Partial<State["goal"]>>();

  function draw() {
    const see = [view.x, view.y, view.width / view.scale, view.height / view.scale];
    const order = (["room", ...pieces] as const).map(name => [name, layers.get(name)] as const);
    if (!gl) {
      if (!flat) return;
      flat.setTransform(canvas.width / see[2], 0, 0, canvas.height / see[3], -see[0] * canvas.width / see[2], -see[1] * canvas.height / see[3]);
      for (const [name, layer] of order) if (layer) {
        const { image, box, state } = layer, room = name === "room", half = image.height / 2;
        [room ? view.painted : state.paint, room ? view.drawn : state.pencil].forEach((alpha, i) => {
          flat!.globalAlpha = alpha;
          flat!.drawImage(image, 0, half * i, image.width, half, box[0], box[1], box[2], box[3]);
        });
      }
      if (night) {
        Object.assign(flat, { globalAlpha: 1, globalCompositeOperation: "multiply", fillStyle: "#4e5058" });
        flat.fillRect(0, 0, ROOM.width, ROOM.height);
        flat.globalCompositeOperation = "source-over";
      }
      return;
    }
    gl.viewport(0, 0, canvas.width, canvas.height);
    gl.clearColor(0, 0, 0, 0);
    gl.clear(gl.COLOR_BUFFER_BIT);
    gl.uniform4f(uniforms.view, see[0], see[1], see[2], see[3]);
    gl.uniform1f(uniforms.edge, view.below ? 68 / view.scale : 0);
    gl.uniform1i(uniforms.night, +night);
    // The lamp belongs to the last things that come into the room, and is switched on when they have dried.
    const on = Math.min(1, Math.max(0, ((layers.get("home")?.state.paint ?? 0) - .5) / .4));
    gl.uniform1f(uniforms.lamp, on * on * (3 - 2 * on));
    for (const [name, layer] of order) {
      if (!layer?.texture || name !== "room" && !layer.state.paint && !layer.state.pencil) continue;
      const room = name === "room", near = room ? 0 : NEAR[name as Piece] * LEAN, [left, top, width, height] = layer.box;
      const x = left - eye.x * near, y = top - eye.y * near * .4;
      gl.activeTexture(gl.TEXTURE0);
      gl.bindTexture(gl.TEXTURE_2D, layer.texture);
      gl.uniform4f(uniforms.box, x, y, width, height);
      gl.uniform2f(uniforms.start, x + width * .5, y + height * .7);
      gl.uniform1f(uniforms.reach, Math.hypot(width * .5, height * .7));
      gl.uniform1f(uniforms.paint, room ? view.painted : layer.state.paint);
      gl.uniform1f(uniforms.pencil, room ? view.drawn : layer.state.pencil);
      gl.uniform1f(uniforms.glow, layer.state.glow);
      gl.uniform1i(uniforms.room, +room);
      gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
    }
  }

  function tick(now: number) {
    const passed = Math.min(now - (last || now), 60);
    let busy = false;
    last = now;
    for (const { state } of layers.values()) for (const key of ["paint", "pencil", "glow"] as const) {
      const rest = state.goal[key] - state[key];
      if (!rest) continue;
      const step = PACE[key][rest > 0 ? 0 : 1] * passed;
      state[key] = still || Math.abs(rest) <= step ? state.goal[key] : state[key] + Math.sign(rest) * step;
      busy ||= state[key] !== state.goal[key];
    }
    const far = view.close ? goalX() - view.x : 0;
    let changed = Boolean(far);
    if (layers.has("room")) for (const key of ["drawn", "painted"] as const) {
      const rest = aim[key] - view[key];
      if (!rest) continue;
      view[key] = still || Math.abs(rest) < .002 ? aim[key] : view[key] + rest * (1 - Math.exp(-passed / 110));
      changed = true;
      busy ||= view[key] !== aim[key];
    }
    if (Math.abs(far) > .5) { view.x += still ? far : far * (1 - Math.exp(-passed / 320)); busy = true; }
    if (eye.x !== eye.toX || eye.y !== eye.toY) {
      const part = 1 - Math.exp(-passed / 240), there = Math.hypot(eye.toX - eye.x, eye.toY - eye.y) < .004;
      eye.x = there ? eye.toX : eye.x + (eye.toX - eye.x) * part;
      eye.y = there ? eye.toY : eye.y + (eye.toY - eye.y) * part;
      busy ||= !there;
    }
    if (changed) moved(view);
    draw();
    frame = busy ? requestAnimationFrame(tick) : 0;
    if (!busy) last = 0;
  }
  function wake() { frame ||= requestAnimationFrame(tick); }
  const goalX = () => Math.min(Math.max(focus - view.width / view.scale / 2, WALL), ROOM.width - view.width / view.scale);

  function set(piece: Piece, goal: Partial<State["goal"]>) {
    wanted.set(piece, { ...wanted.get(piece), ...goal });
    const layer = layers.get(piece);
    if (layer) { Object.assign(layer.state.goal, goal); wake(); }
  }

  return {
    view,
    /** Make the paint and fetch the pictures: the room first, then its furniture. */
    async load() {
      if (gone) return;
      gl = canvas.getContext("webgl2", { antialias: false, depth: false, powerPreference: "low-power" });
      if (gl) await prepare(gl);
      else flat = canvas.getContext("2d");
      await load("room");
      await Promise.all(pieces.map(load));
    },
    /** Fit the room to the canvas: all of it on a wide screen, a part that follows the furniture on a narrow one.
     * below: its upper edge lies on the page, and must not be a straight cut. */
    resize(below = false) {
      const { clientWidth: width, clientHeight: height } = canvas;
      if (!width || !height) return;
      const sharp = Math.min(devicePixelRatio || 1, 2, Math.sqrt(4.2e6 / (width * height)));
      canvas.width = Math.round(width * sharp);
      canvas.height = Math.round(height * sharp);
      view.close = width / height < 1.42;
      view.width = width; view.height = height;
      view.below = below;
      view.scale = view.close ? Math.max(height / 1690, width / (ROOM.width - WALL)) : Math.max(width / ROOM.width, height / ROOM.height);
      view.y = ROOM.height - height / view.scale;
      view.x = view.close ? goalX() : ROOM.width - width / view.scale;
      moved(view);
      if (layers.size) draw();
    },
    /** After dark the same room is lit by the moon and by its lamp. */
    night(on: boolean) { if (on !== night) { night = on; if (layers.size) draw(); } },
    /** Draw and paint the empty room, each 0 to 1. */
    empty(drawn: number, painted: number) {
      if (still || drawn === aim.drawn && painted === aim.painted) return;
      Object.assign(aim, { drawn, painted });
      wake();
    },
    show(piece: Piece, on: boolean) { set(piece, { paint: +on, ...(on ? {} : { pencil: 0 }) }); },
    sketch(piece: Piece, on: boolean) { set(piece, { pencil: +on }); },
    glow(piece: Piece, on: boolean) { set(piece, { glow: +on }); },
    /** On a narrow screen, turn to this piece. */
    lookAt(piece: Piece) { focus = piece === "home" ? 1980 : BOXES[piece][0] + BOXES[piece][2] / 2; wake(); },
    /** Look around a little: -1 to 1 across and down. */
    look(x: number, y: number) { if (!still) { eye.toX = x; eye.toY = y; wake(); } },
    turn(by: number) { focus = view.x + view.width / view.scale / 2 - by / view.scale; view.x = goalX(); wake(); },
    /** The piece at a point of the canvas; those already in the room come first. */
    at(x: number, y: number) {
      const px = view.x + x / view.scale, py = view.y + y / view.scale;
      const hit = [...pieces].reverse().filter(name => {
        const layer = layers.get(name);
        if (!layer) return false;
        const [left, top, width, height] = layer.box, i = Math.floor((px - left) / MASK), j = Math.floor((py - top) / MASK);
        return i >= 0 && j >= 0 && i < Math.ceil(width / MASK) && j < Math.ceil(height / MASK) && layer.body[(j * Math.ceil(width / MASK) + i) * 4 + 3] > 236;
      });
      return hit.find(name => layers.get(name)!.state.goal.paint) ?? hit[0];
    },
    end() {
      gone = true;
      cancelAnimationFrame(frame);
      flow?.close();
      for (const { image, texture } of layers.values()) { image.close(); gl?.deleteTexture(texture); }
      layers.clear();
    },
  };
}
