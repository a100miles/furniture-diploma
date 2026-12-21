# aula frontend

Use Node.js 20 or newer. Run these commands from `frontend/`.

```sh
npm ci
npm run dev
```

Open the URL printed by Vite. The MVP runs without a backend. The landing page at `/` links to `/planner`. Direct requests to `/planner` need an `index.html` fallback on a static host. Vite dev and preview already support this.

The original proof of concept still runs at `/prototype.html` in development with the [prototype backend](../README.md#setup-and-running). Its React entry and screens remain in `src/`. The production build includes only the new entry.

## Trying the planner

Start with an empty room. Dimensions accept 1–50 metres. Choose a category or type a query like “modern sofa”. Search matches words against sample names, categories, finishes and styles. Each result fits the empty room in at least one orientation and costs at most the entered budget. The total tracks all placed pieces and warns about overspending. Prices are illustrative amounts in tenge.

Select a product for details or use its plus button. Drag a piece in 3D or 2D, or select it in the room list and use the arrow keys. Each step moves 5 cm, or 25 cm while holding Shift. R rotates a quarter turn, Delete removes the piece and Escape clears selection. Overlapping pieces are flagged. WebGL 2 enables the 3D view. The floor plan works without it.

**Save project** writes one room, budget, style and placements to this browser for the current origin. Reopening the planner restores that snapshot. Later saves replace it. Unsaved edits disappear on reload.

## Integration boundaries

| Area | Current implementation and next step |
| --- | --- |
| Routing and composition | `app/main.tsx` and `app/pages/` use standard links and load the planner separately. Shared controls live in `app/ui/`. |
| Editor | `app/state/` owns selections, edits and placement. It shares room types, footprint checks and snapping with `src/lib/`. The editor uses metres and floor-centred item coordinates. |
| Discovery | `app/services/catalog.ts` contains 12 fixtures and a local filter. Replace the sample lookup and filter with catalog and recommendation responses keyed by stable IDs. The prototype FastAPI client in `src/lib/api.ts` shows current contracts. Its recommendation endpoint has no free-text field. Agree on the query contract and surface loading and error states before enabling AI. |
| Projects | `app/services/projects.ts` handles validation and local storage. Replace the local adapter with project endpoints and keep sample IDs separate from live catalog IDs. |
| Visualization | `app/features/room/` shares placements between React Three Fiber and the floor plan. Replace the simplified shapes in `model.ts` with dimensioned models. The window and sunlight are visual cues only. |

## Assets and checks

The owner-supplied `public/house.jpeg` is unchanged. Its SHA-256 is `24ea1d6f62a788f70565bbde2dcb3d038d7b288573256ec1f7eab197f35acde9`. Product previews in `public/furniture/` are local WebP renders of the sample Three.js models. Google Sans is served locally from Fontsource.

Run `npm test` for geometry, filtering and persistence checks. Run `npm run build` to type-check and bundle the MVP, then `npm run preview` to serve `dist/`.
