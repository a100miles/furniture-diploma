import { useFrame, useThree } from "@react-three/fiber";
import { createContext, useCallback, useContext, useEffect, useLayoutEffect, useMemo, useRef, type ReactNode } from "react";
import type { Object3D, OrthographicCamera, Scene } from "three";
import { Lighting, surroundings } from "./lighting";
import { dusk } from "./materials";
import { Pipeline } from "./pipeline";

interface Stage {
  /** Something in the room changed, so its light has to be gathered again. */
  refresh: () => void;
  /** Compiles what an object needs without stopping the page, before it is shown. */
  warm: (object: Object3D) => Promise<unknown>;
  /** Keeps the first picture back until this is done, so the room never assembles in view. */
  hold: (job: Promise<unknown>) => void;
  lighting: Lighting;
}
const Context = createContext<Stage | null>(null);
export const useStage = () => useContext(Context)!;

/** Longest wait for downloads. After it the room opens with simple shapes in place of what is missing. */
const PATIENCE = 7000;
const pause = (ms: number) => new Promise(done => setTimeout(done, ms));

/** Draws the room, and on top of it the outlines in `overlay`, which stay sharp in both styles. */
export function StageView({ watercolor, night, page, overlay, onDrawn, children }: {
  watercolor: boolean; night: boolean; page: "light" | "dark"; overlay: Scene; onDrawn: () => void; children: ReactNode;
}) {
  const { gl, scene, camera, invalidate } = useThree();
  const pipeline = useMemo(() => new Pipeline(), []);
  const lighting = useMemo(() => new Lighting(), []);
  const warmed = useRef(false);
  const held = useRef(new Set<Promise<unknown>>());
  const timer = useRef<number>();

  const refresh = useCallback(() => {
    pipeline.refresh();
    invalidate();
  }, [pipeline, invalidate]);
  const warm = useCallback((object: Object3D) => {
    const target = gl.getRenderTarget();
    gl.setRenderTarget(pipeline.live);
    const job = gl.compileAsync(object, camera, scene);
    gl.setRenderTarget(target);
    return job;
  }, [gl, camera, scene, pipeline]);

  const hold = useCallback((job: Promise<unknown>) => {
    if (!warmed.current) held.current.add(job);
  }, []);

  useLayoutEffect(() => {
    // Reading a program's log waits for the driver. Errors still show while developing.
    gl.debug.checkShaderErrors = import.meta.env.DEV;
    const around = surroundings(gl);
    scene.environment = around.texture;
    return () => {
      scene.environment = null;
      around.dispose();
    };
  }, [gl, scene]);
  useEffect(() => () => {
    window.clearTimeout(timer.current);
    pipeline.dispose();
    lighting.dispose();
  }, [pipeline, lighting]);
  useEffect(invalidate, [invalidate, watercolor]);
  const opened = useRef(false), change = useRef(0);
  useLayoutEffect(() => {
    dusk(night);
    pipeline.setting(page);
    scene.environmentIntensity = night ? .05 : .42;
    refresh();
  }, [night, page, pipeline, scene, refresh]);
  useLayoutEffect(() => {
    if (!opened.current) return;
    // Every material is compiled again for the lamps. Until then the last picture stays.
    const mine = ++change.current;
    warmed.current = false;
    void warm(scene).then(() => {
      if (mine !== change.current) return;
      warmed.current = true;
      refresh();
    });
  }, [night]);
  useEffect(() => {
    let live = true;
    (async () => {
      const limit = performance.now() + PATIENCE;
      // Walls and floors do not have to wait for the furniture.
      void warm(scene);
      hold(pipeline.prepare(gl, scene, camera, watercolor));
      while (held.current.size && performance.now() < limit) {
        const jobs = [...held.current];
        held.current.clear();
        await Promise.race([Promise.allSettled(jobs), pause(limit - performance.now())]);
        // What has arrived may show new parts, which wait for downloads of their own.
        await pause(20);
      }
      await warm(scene);
      if (!live) return;
      warmed.current = opened.current = true;
      refresh();
    })();
    return () => { live = false; };
  }, [warm, hold, scene, refresh]);

  const drawn = useRef(false);
  useFrame(() => {
    window.clearTimeout(timer.current);
    if (!warmed.current) return;
    const wait = pipeline.render(gl, scene, camera as OrthographicCamera, lighting, watercolor, performance.now());
    if (overlay.children.length) {
      const clear = gl.autoClear;
      gl.autoClear = false;
      gl.render(overlay, camera);
      gl.autoClear = clear;
    }
    if (wait === 0) invalidate();
    else if (wait !== null) timer.current = window.setTimeout(invalidate, wait);
    if (!drawn.current) {
      drawn.current = true;
      onDrawn();
    }
  }, 1);

  const stage = useMemo(() => ({ refresh, warm, hold, lighting }), [refresh, warm, hold, lighting]);
  return <Context.Provider value={stage}>
    <primitive object={lighting.group} dispose={null} />
    {children}
  </Context.Provider>;
}
