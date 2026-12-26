import {
  DataTexture, DepthTexture, LinearFilter, RepeatWrapping, ShaderMaterial, SRGBColorSpace,
  Vector2, WebGLRenderTarget, type Camera, type Scene, type WebGLRenderer,
} from "three";
import { FullScreenQuad } from "three/examples/jsm/postprocessing/Pass.js";
import fragmentShader from "./watercolor.frag?raw";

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

/** Render once into colour and depth, then paint the room in one full-screen pass. */
export function createWatercolor() {
  const paper = paperNoise();
  const target = new WebGLRenderTarget(1, 1, {
    colorSpace: SRGBColorSpace, depthTexture: new DepthTexture(1, 1),
  });
  const size = new Vector2();
  const material = new ShaderMaterial({
    uniforms: {
      room: { value: target.texture },
      depth: { value: target.depthTexture },
      paper: { value: paper },
      size: { value: size },
      depthRange: { value: 0 },
    },
    vertexShader: `
      varying vec2 vUv;
      void main() {
        vUv = uv;
        gl_Position = vec4(position.xy, 0., 1.);
      }`,
    fragmentShader,
    depthWrite: false, depthTest: false, toneMapped: false,
  });
  const quad = new FullScreenQuad(material);
  return {
    render(gl: WebGLRenderer, scene: Scene, camera: Camera & { near: number; far: number }) {
      gl.getSize(size);
      const dpr = gl.getPixelRatio();
      target.setSize(Math.round(size.x * dpr), Math.round(size.y * dpr));
      material.uniforms.depthRange.value = camera.far - camera.near;
      gl.setRenderTarget(target);
      gl.render(scene, camera);
      gl.setRenderTarget(null);
      quad.render(gl);
    },
    dispose() {
      target.dispose();
      paper.dispose();
      material.dispose();
      quad.dispose();
    },
  };
}
