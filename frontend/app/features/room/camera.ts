export const homeView = { azimuth: .65, elevation: .61 };
export type View = typeof homeView;
export type WallMode = "cut" | "low" | "full";

export function orbitFrom(view: View, dx: number, dy: number): View {
  return {
    azimuth: view.azimuth - dx / 155,
    elevation: Math.max(.23, Math.min(1.49, view.elevation + dy / 200)),
  };
}

/** Project the extents, not a single diagonal, so opposite corners never cancel. */
export function projectedSize(w: number, d: number, h: number, view: View) {
  const x = Math.abs(Math.sin(view.azimuth)), z = Math.abs(Math.cos(view.azimuth));
  return [(w + .36) * z + (d + .36) * x,
    ((w + .36) * x + (d + .36) * z) * Math.sin(view.elevation) + (h + .18) * Math.cos(view.elevation)];
}
