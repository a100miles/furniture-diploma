import { useMemo, useRef } from "react";
import { type DirectionalLight, DoubleSide, Object3D, Path, Shape } from "three";
import type { PlannerRoom } from "../../services/openings";
import { daylightWalls, lightPosition, type LightAngles } from "./windowLight";

// The cutaway and the sky behind the glass should not affect the shadow maps.
// Close the room for light only, leaving holes exactly where the panes are.
function masks(room: PlannerRoom) {
  return daylightWalls(room).map(wall => {
    const shape = new Shape();
    const h = room.height + .04;
    shape.moveTo(-.04, -.04);
    shape.lineTo(wall.length + .04, -.04);
    shape.lineTo(wall.length + .04, h);
    shape.lineTo(-.04, h);
    shape.closePath();
    for (const { x, bottom, width, height } of wall.panes) {
      const pane = new Path();
      pane.moveTo(x - width / 2, bottom);
      pane.lineTo(x - width / 2, bottom + height);
      pane.lineTo(x + width / 2, bottom + height);
      pane.lineTo(x + width / 2, bottom);
      pane.closePath();
      shape.holes.push(pane);
    }
    return { ...wall, shape };
  });
}

function ShadowOnly() {
  return <meshBasicMaterial colorWrite={false} depthWrite={false} side={DoubleSide} />;
}

function WindowLight({ room, wall, angles, target }: {
  room: PlannerRoom; wall: ReturnType<typeof masks>[number]; angles: LightAngles; target: Object3D;
}) {
  const light = useRef<DirectionalLight>(null);
  const radius = Math.hypot(room.width, room.height, room.length) * .55;
  return <>
    <directionalLight ref={light} castShadow target={target}
      position={lightPosition(room, wall.rotation, angles)} color="#ffebc4" intensity={2.5}
      shadow-mapSize-width={1024} shadow-mapSize-height={1024} shadow-normalBias={.009}
      shadow-camera-left={-radius} shadow-camera-right={radius}
      shadow-camera-top={radius} shadow-camera-bottom={-radius} shadow-camera-far={4 * radius}
      onUpdate={sun => sun.shadow.camera.updateProjectionMatrix()} />
    {/* Cover these panes when rendering another wall's shadow map. Otherwise
        an oblique beam could enter twice through neighbouring windows. */}
    <group position={wall.position} rotation-y={wall.rotation}>
      <mesh position={[wall.length / 2, room.height / 2, 0]} raycast={() => {}} castShadow
        onBeforeShadow={(_, __, ___, camera, geometry) => {
          geometry.setDrawRange(0, camera === light.current?.shadow.camera ? 0 : Infinity);
        }}>
        <planeGeometry args={[wall.length, room.height]} />
        <ShadowOnly />
      </mesh>
    </group>
  </>;
}

export function Daylight({ room, angles }: { room: PlannerRoom; angles: LightAngles }) {
  const { width, height, length } = room;
  const walls = useMemo(() => masks(room), [room]);
  const target = useMemo(() => new Object3D(), []);
  if (!room.windows?.length) return null;
  return <>
    <primitive object={target} position={[width / 2, height / 2, length / 2]} />
    <mesh castShadow position={[width / 2, height + .02, length / 2]} rotation-x={Math.PI / 2} raycast={() => {}}>
      <planeGeometry args={[width + .08, length + .08]} />
      <ShadowOnly />
    </mesh>
    {walls.map(wall => <group key={wall.wall}>
      <mesh position={wall.position} rotation-y={wall.rotation} castShadow raycast={() => {}}>
        <shapeGeometry args={[wall.shape]} />
        <ShadowOnly />
      </mesh>
      {wall.panes.length > 0 && <WindowLight room={room} wall={wall} angles={angles} target={target} />}
    </group>)}
  </>;
}
