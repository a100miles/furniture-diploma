# aula frontend

Use Node.js 20 or newer. Run these commands from `frontend/`.

```sh
npm ci
npm run dev
```

Open the URL printed by Vite. The MVP runs without a backend. To connect AI recommendations, start the [AI service](../docs/ai-service.md#10-running-locally) and set `VITE_AI_URL` (for example `http://127.0.0.1:8001`) before `npm run dev` or `npm run build`. Without it the planner uses the labelled demo catalogue. The landing page at `/` links to `/planner`. Direct requests to `/planner` need an `index.html` fallback on a static host. Vite dev and preview already support this.

The original proof of concept still runs at `/prototype.html` in development with the [prototype backend](../README.md#setup-and-running). Its React entry and screens remain in `src/`. The production build includes only the new entry.

## Trying the planner

Start with an empty room. Dimensions accept 1–50 metres. Choose a category or type a query like “modern sofa”. Search matches words against sample names, categories, finishes and styles. Each result fits the empty room in at least one orientation and costs at most the entered budget. The total tracks all placed pieces and warns about overspending. Prices are illustrative amounts in tenge.

Select a product for details or use its plus button. Drag a piece in 3D or 2D, or select it in the room list and use the arrow keys. Each step moves 5 cm, or 25 cm while holding Shift. R rotates a quarter turn, Delete removes the piece and Escape clears selection. Overlapping pieces are flagged. WebGL 2 enables the 3D view. The floor plan works without it.

**Watercolor** starts on in 3D. Use the brush button to switch it off or back on for either Simple or ABO furniture. This browser remembers the choice. Selection and conflict outlines are drawn after the watercolor effect. Both views use catalogue dimensions for placement.

With at least one window, open **Window light** using the sun button. **Direction** turns the rays relative to each windowed wall. **Height** raises or lowers the light, and **Reset** restores the initial angles. These angles last until the planner reloads. Editing panes or moving furniture changes the light and shadows, including for windows on the cutaway walls. This is an illustrative preview with one light per windowed wall.

With the AI service connected, describe what you need in English or Russian, such as “a beige sofa and a coffee table under 300 000 tenge”. The panel shows loading, clarifying questions, empty results and errors. Results are real catalogue listings with verified dimensions, prices, reasons and a store link. **Add set to room** places a set that was checked together. A single piece goes to its suggested spot if it is still free. The search bar switches between AI search and the demo catalogue.

New rooms have a door and window. **Arrange** checks every placement, including the door swing. The pencil beside it opens **Arrange with instructions**. Try “Put the sofa on the right wall and the coffee table in front of it.” Qwen supplies preferences and the solver checks the layout. Choose a style in Room settings to change the generic ABO models.

**Floor plan analyzer** in Room settings accepts PNG, JPEG and WebP plans. Select one detected room or drag inside its walls. With the AI service configured, a DeepFloorplan CNN recognises rooms, doors and windows. Room sizes printed on the plan are read with OCR, otherwise the size is estimated from doorways; check it against a measured wall ([details](../docs/ai-service.md#9a-floor-plan-recognition-cnn)). Without the service, the image stays in the browser: enter a measured width, check the length and entrance, and optionally select a wall for a centred window. With the AI service configured, describe the room to preview a furnished layout using the demo catalogue. Applying the preview replaces the current room. Undo restores the previous project until the next edit.

**Whole apartment** (the analyzer's default with the AI service) recreates every wall, door, window and room 1:1 from the plan, using the printed room sizes as the scale ([details](../docs/ai-service.md#9b-whole-apartment-reconstruction)). Correct the overall width if needed and choose a room. The planner then shows the whole flat, with the chosen room editable at its exact size. Click another room's label, or use **Room to furnish**, to furnish it. Each room keeps its furniture, and the budget covers the whole apartment.

**Save project** writes one room, budget, style and placements to this browser for the current origin. Real products are saved as snapshots of their listing, including the date their price was collected. Saves from earlier versions still load. Reopening the planner restores that snapshot. Later saves replace it. Unsaved edits disappear on reload.

## Integration boundaries

| Area | Current implementation and next step |
| --- | --- |
| Routing and composition | `app/main.tsx` and `app/pages/` use standard links and load the planner separately. Shared controls live in `app/ui/`. |
| Editor | `app/state/` owns selections, edits and placement. It shares room types, footprint checks and snapping with `src/lib/`. The editor uses metres and floor-centred item coordinates. |
| Discovery | Three modes below the search box. **AI search**: `app/services/ai.ts` and `app/state/useDiscovery.ts` call `/v1/recommendations` with cancellation and stale-response protection; `app/features/AiDiscovery.tsx` shows its states and results. **Catalogue**: `app/state/useCatalog.ts` and `app/features/CatalogDiscovery.tsx` browse the marketplace snapshot through `/v1/catalog`, without the language model. **Demo**: `app/services/catalog.ts` keeps the 12 demo fixtures and keyword filter for offline use. `app/services/listing.ts` validates marketplace products. |
| Room | `app/services/openings.ts` and `app/features/Openings.tsx` edit doors and windows per wall, with the same door squares and window rule (only pieces lower than the sill in front of a window) in the editor and in requests. **Arrange** in the workspace lays out every piece through `/v1/layout`, applies it only if all pieces fit and pass the planner's checks, and offers Undo. |
| Projects | `app/services/projects.ts` handles validation and local storage, including listing snapshots for real products. Sample IDs (`oslo`) and catalogue IDs (`mebel_kz:296368`) never collide. Replace the local adapter with project endpoints later. |
| Visualization | `app/features/room/` shares placements between React Three Fiber and the floor plan. `model.ts` draws parametric shapes. `npm run models` installs 35 generic models from Amazon Berkeley Objects (CC BY 4.0, credited in the view) that the 3D view scales to each product's size, labelled as generic, with **Simple / ABO** to switch ([details](../docs/ai-service.md#9-frontend-integration)). Product-specific models remain open. `Shell.tsx` cuts doors and windows into the visible walls and marks those in the hidden walls on the floor. Sunlight is a visual cue only. |

## Assets and checks

The owner-supplied `public/house.jpeg` is unchanged. Its SHA-256 is `24ea1d6f62a788f70565bbde2dcb3d038d7b288573256ec1f7eab197f35acde9`. Product previews in `public/furniture/` are local WebP renders of the sample Three.js models. Google Sans is served locally from Fontsource.

Run `npm test` for geometry, filtering, persistence, doors and windows, arrangement, AI client, catalogue and generic-model checks. With the AI service running, `AULA_LIVE_AI_URL=http://127.0.0.1:8001 npx vitest run app/services/ai.live.test.ts` checks the live integration. Run `npm run build` to type-check and bundle the MVP, then `npm run preview` to serve `dist/`.
