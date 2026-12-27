import { BackSide, ConstantAlphaFactor, CustomBlending, DataTexture, DepthTexture, Group, HalfFloatType, LinearFilter, Matrix4, Mesh,
  MeshDepthMaterial, MeshDistanceMaterial, NoBlending, OneMinusConstantAlphaFactor, OrthographicCamera, PlaneGeometry, RepeatWrapping, RGBADepthPacking,
  ShaderMaterial, Vector2, Vector3, WebGLRenderTarget, type Camera, type Material, type Scene, type WebGLRenderer } from "three";
import { FullScreenQuad } from "three/examples/jsm/postprocessing/Pass.js";
import { estimate } from "./materials";
import type { Lighting } from "./lighting";
import watercolorShader from "./watercolor.frag?raw";

/** Frames averaged for the resting picture, and how long the view must rest first. */
export const SAMPLES = 64;
const REST = 110;

/** The paper of the watercolour, as in workspace.css. */
const PAGE = { light: [241 / 255, 240 / 255, 233 / 255], dark: [15 / 255, 28 / 255, 38 / 255] } as const;

const cover = /* glsl */`
  varying vec2 vUv;
  void main() {
    vUv = uv;
    gl_Position = vec4(position.xy, 0., 1.);
  }`;

/** Repeatable, screen-space paper. Nothing is animated while the room is idle. */
function paperNoise() {
  const size = 256;
  const data = new Uint8Array(size * size * 4);
  let seed = 1973;
  for (let i = 0; i < data.length; i++) {
    seed = seed * 16807 % 2147483647;
    data[i] = seed & 255;
  }
  const noise = new DataTexture(data, size, size);
  noise.wrapS = noise.wrapT = RepeatWrapping;
  noise.magFilter = noise.minFilter = LinearFilter;
  noise.needsUpdate = true;
  return noise;
}

/**
 * Draws the room in linear light, then develops it like a photograph. A moving view is drawn once per
 * frame. Once it rests, many frames with slightly different light and pixel positions are averaged,
 * which gives soft shadows, shading in corners and clean edges.
 */
export class Pipeline {
  /** The moving view. Shaders are compiled for targets like this one. */
  readonly live = new WebGLRenderTarget(1, 1, { type: HalfFloatType, samples: 4, depthTexture: new DepthTexture(1, 1) });
  private one = new WebGLRenderTarget(1, 1, { type: HalfFloatType });
  private sum = new WebGLRenderTarget(1, 1, { type: HalfFloatType, depthBuffer: false });
  private paper = paperNoise();
  private size = new Vector2();
  private pixels = new Vector2();
  private camera = new Matrix4();
  private lens = new Matrix4();
  private gathered = 0;
  private stale = true;
  private rested = 0;
  private average = new ShaderMaterial({
    uniforms: { picture: { value: this.one.texture } },
    vertexShader: cover,
    fragmentShader: "uniform sampler2D picture; varying vec2 vUv; void main() { gl_FragColor = texture2D(picture, vUv); }",
    depthTest: false, depthWrite: false, transparent: true,
    blending: CustomBlending, blendSrc: ConstantAlphaFactor, blendDst: OneMinusConstantAlphaFactor,
  });
  private uniforms = {
    live: { value: this.live.texture }, still: { value: this.sum.texture }, settled: { value: 0 },
    depth: { value: this.live.depthTexture }, paper: { value: this.paper }, size: { value: this.size },
    depthRange: { value: 0 }, page: { value: new Vector3(...PAGE.light) },
  };
  private photo = this.output(/* glsl */`
    uniform sampler2D live;
    uniform sampler2D still;
    uniform sampler2D paper;
    uniform float settled;
    varying vec2 vUv;
    void main() {
      vec4 c = mix(texture2D(live, vUv), texture2D(still, vUv), settled);
      gl_FragColor = vec4(c.rgb / max(c.a, 1e-4), 1.);
      #include <tonemapping_fragment>
      #include <colorspace_fragment>
      // A trace of grain keeps smooth walls from banding.
      gl_FragColor.rgb += (texture2D(paper, gl_FragCoord.xy / 256.).rgb - .5) / 200.;
      gl_FragColor = vec4(gl_FragColor.rgb * c.a, c.a);
    }`);
  private painting = this.output(watercolorShader);
  private quad = new FullScreenQuad(this.photo);

  private output(fragmentShader: string) {
    return new ShaderMaterial({ uniforms: this.uniforms, vertexShader: cover, fragmentShader,
      depthTest: false, depthWrite: false, blending: NoBlending });
  }

  /** Compiles what is not in the scene itself: shadows, averaging and the final picture. */
  prepare(gl: WebGLRenderer, scene: Scene, camera: Camera, watercolor: boolean) {
    const sheet = new PlaneGeometry(1, 1);
    const compile = (target: WebGLRenderTarget | null, ...materials: Material[]) => {
      gl.setRenderTarget(target);
      return gl.compileAsync(new Group().add(...materials.map(m => new Mesh(sheet, m))), camera, scene);
    };
    const jobs = [compile(this.sum, this.average, new MeshDepthMaterial({ depthPacking: RGBADepthPacking, side: BackSide }), new MeshDistanceMaterial({ side: BackSide })),
      compile(null, watercolor ? this.painting : this.photo)];
    return Promise.all(jobs);
  }

  /** The colour of the page around the room, which shines through the watercolour. */
  setting(page: keyof typeof PAGE) { this.uniforms.page.value.set(...PAGE[page]); }

  /** The room changed, so its shadows have to be drawn again. */
  refresh() { this.stale = true; }

  /** Draws one frame. Returns how long to wait before the next one, or null when the picture is finished. */
  render(gl: WebGLRenderer, scene: Scene, camera: OrthographicCamera, lighting: Lighting, watercolor: boolean, now: number) {
    gl.getSize(this.size);
    gl.getDrawingBufferSize(this.pixels);
    const { x, y } = this.pixels;
    if (this.live.width !== x || this.live.height !== y) {
      for (const target of [this.live, this.one, this.sum]) target.setSize(x, y);
      this.rested = -1;
    }
    const still = this.rested >= 0 && this.camera.equals(camera.matrixWorld) && this.lens.equals(camera.projectionMatrix);
    gl.shadowMap.autoUpdate = false;
    if (!still || this.stale) {
      this.camera.copy(camera.matrixWorld);
      this.lens.copy(camera.projectionMatrix);
      lighting.estimated();
      estimate.value = 1;
      // Turning the view moves no shadow, but gathering leaves the last sample's behind.
      gl.shadowMap.needsUpdate = this.stale || this.gathered > 0;
      gl.setRenderTarget(this.live);
      gl.render(scene, camera);
      this.gathered = 0;
      this.stale = false;
      this.rested = now;
    } else if (now - this.rested >= REST && this.gathered < SAMPLES) {
      const i = this.gathered++;
      lighting.sample(i);
      estimate.value = 0;
      gl.shadowMap.needsUpdate = true;
      const at = (n: number) => (.5 + i * n) % 1 - .5;
      camera.setViewOffset(x, y, 1.1 * at(.7548776662466927), 1.1 * at(.5698402909980532), x, y);
      gl.setRenderTarget(this.one);
      gl.render(scene, camera);
      camera.clearViewOffset();
      this.average.blendAlpha = 1 / this.gathered;
      this.quad.material = this.average;
      const clear = gl.autoClear;
      gl.autoClear = false;
      gl.setRenderTarget(this.sum);
      this.quad.render(gl);
      gl.autoClear = clear;
    }
    // The first samples are grainy: let them in once there are enough to be smooth.
    const t = Math.max(0, Math.min(1, (this.gathered - 10) / 30));
    this.uniforms.settled.value = t * t * (3 - 2 * t);
    this.uniforms.depthRange.value = camera.far - camera.near;
    this.quad.material = watercolor ? this.painting : this.photo;
    gl.setRenderTarget(null);
    this.quad.render(gl);
    if (this.gathered >= SAMPLES) return null;
    return Math.max(0, REST - (now - this.rested));
  }

  dispose() {
    for (const target of [this.live, this.one, this.sum]) target.dispose();
    this.live.depthTexture?.dispose();
    this.paper.dispose();
    for (const material of [this.photo, this.painting, this.average]) material.dispose();
    this.quad.dispose();
  }
}
