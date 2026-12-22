# aula frontend

Use Node.js 20 or newer. Run these commands from `frontend/`.

```sh
npm ci
npm run dev
```

Open the URL printed by Vite. The landing page links to `/planner`. Development proxies `/aula-api` to the [AI service](../docs/ai-service.md#10-running-locally) on port 8001. To launch the full stack after installing dependencies and model files, run `.venv\Scripts\python.exe -m ai.dev` from the repository root. Use `VITE_AI_URL=off` for a standalone demo. Production builds use the demo unless you set `VITE_AI_URL` to your service URL before building. Static hosts need an `index.html` fallback for `/planner`.

The original proof of concept still runs at `/prototype.html` in development with the [prototype backend](../README.md#setup-and-running). Its React entry and screens remain in `src/`. The production build includes only the new entry.

## Trying the planner

The initial room is 5 × 4 m. Dimensions accept 1–50 metres. In **Find furniture**, choose **Catalogue** for direct search or **AI search** for natural language requests. The store menu shows indexed catalogues. Mebel.kz is the default. LifeDeco.kz is a smaller second snapshot. Each listing has its own collection date and seller link. Confirm the current price and stock before buying. **Demo** uses illustrative products and prices.

Select a product for details or use its plus button. Drag a piece in 3D or 2D, or select it in the room list and use the arrow keys. Each step moves 5 cm, or 25 cm while holding Shift. R rotates a quarter turn, Delete removes the piece and Escape clears selection. Overlapping pieces are flagged. WebGL 2 enables the 3D view. The floor plan works without it.

Drag empty space to rotate through 360° and tilt, or use the turn buttons for 45° steps. Choose **Cutaway**, **Low walls** or **Full walls**. In apartments, **Room only** isolates the current room and **Labels** hides or shows room names. **Reset view** restores the original framing. The brush button toggles an optional watercolor effect. The default view shows plaster and real wood grain from the [credited ABO texture](public/textures/credits.txt).

With at least one window, open **Window light** using the sun button. **Direction** turns the rays relative to each windowed wall. **Height** raises or lowers the light, and **Reset** restores the initial angles. These angles last until the planner reloads. Editing panes or moving furniture changes the light and shadows, including for windows on the cutaway walls. This is an illustrative preview with one light per windowed wall.

Try “a beige sofa and a coffee table under 300 000 tenge”. Reply to clarifying questions or use **Refine this search** to change a request. Enter submits and Shift+Enter starts a new line. **Add set to room** places pieces that were checked together. The furniture budget accounts for items in all rooms.

New rooms have a door and window. Use **Arrange** for automatic placement or **Arrange room** to enter a preference such as “Put the sofa on the right wall and the coffee table in front of it.” An empty room returns product suggestions for review. An occupied room keeps the current pieces and offers **Undo** after moving them. The local solver checks bounds, door swings, window clearance and overlaps. Choose a style in Room settings to change the generic ABO models.

**Floor plan analyzer** in Room settings accepts PNG, JPEG and WebP plans. Select one detected room or drag inside its walls. With the AI service configured, a DeepFloorplan CNN recognises rooms, doors and windows. Room sizes printed on the plan are read with OCR, otherwise the size is estimated from doorways; check it against a measured wall ([details](../docs/ai-service.md#9a-floor-plan-recognition-cnn)). Without the service, the image stays in the browser: enter a measured width, check the length and entrance, and optionally select a wall for a centred window. For a single room, choose a store and enter your preferences to preview a layout using listings from that store. The demo catalogue remains available. Applying the preview replaces the current room. Undo restores the previous project until the next edit.

**Whole apartment** uses wall detection, printed sizes and doorway estimates to build the flat. Check the overlay, correct the width using a known measurement and choose a room. A label or **Room to furnish** switches rooms. Measurements can be trimmed to stay inside walls. Angled walls, unlabelled passages and alcoves can be missed.

**Estimate** covers wall and ceiling painting, laminate and skirting work. It separates materials, labour and furniture. Change any rate, choose **Apply prices**, then **Save project** to keep the changes. Refer to [the cost assumptions](../docs/ai-service.md#finish-estimate) before using the total.

**Save project** writes the rooms, budget, style, unit prices and placements to this browser for the current origin. Real products retain a snapshot of their listing and collection date. Reopening the planner restores that snapshot. Later saves replace it. Unsaved edits disappear on reload.

## Integration boundaries

| Area | Current implementation and next step |
| --- | --- |
| Routing and composition | `app/main.tsx` and `app/pages/` use standard links and load the planner separately. Shared controls live in `app/ui/`. |
| Editor | `app/state/` owns selections, edits and placement. It shares room types, footprint checks and snapping with `src/lib/`. The editor uses metres and floor-centred item coordinates. |
| Discovery | Two tasks and a search method selector. **AI search**: `app/services/ai.ts` and `app/state/useDiscovery.ts` call `/v1/recommendations` with cancellation and stale-response protection; `app/features/AiDiscovery.tsx` shows its states and results. **Catalogue**: `app/state/useCatalog.ts` and `app/features/CatalogDiscovery.tsx` browse the marketplace snapshot through `/v1/catalog`, without the language model. **Demo**: `app/services/catalog.ts` keeps the 12 demo fixtures and keyword filter for offline use. `app/services/listing.ts` validates marketplace products. |
| Room | `app/services/openings.ts` and `app/features/Openings.tsx` edit doors and windows per wall, with the same door squares and window rule (only pieces lower than the sill in front of a window) in the editor and in requests. **Arrange** in the workspace lays out every piece through `/v1/layout`, applies it only if all pieces fit and pass the planner's checks, and offers Undo. |
| Projects | `app/services/projects.ts` handles validation and local storage, including listing snapshots for real products. Sample IDs (`oslo`) and catalogue IDs (`mebel_kz:296368`) never collide. Replace the local adapter with project endpoints later. |
| Visualization | `app/features/room/` shares placements between React Three Fiber and the floor plan. `model.ts` draws parametric shapes. `npm run models` installs 35 generic models from Amazon Berkeley Objects (CC BY 4.0, credited in the view) that the 3D view scales to each product's size, labelled as generic, with **Simple / ABO** to switch ([details](../docs/ai-service.md#9-frontend-integration)). Product-specific models remain open. `Shell.tsx` cuts doors and windows into the visible walls and marks those in the hidden walls on the floor. Sunlight is a visual cue only. |

## Assets and checks

The owner-supplied `public/house.jpeg` is unchanged. Its SHA-256 is `24ea1d6f62a788f70565bbde2dcb3d038d7b288573256ec1f7eab197f35acde9`. Product previews in `public/furniture/` are local WebP renders of the sample Three.js models. Google Sans is served locally from Fontsource.

Run `npm test` for geometry, filtering, persistence, doors and windows, arrangement, AI client, catalogue and generic-model checks. With the AI service running, `AULA_LIVE_AI_URL=http://127.0.0.1:8001 npx vitest run app/services/ai.live.test.ts` checks the live integration. Run `npm run build` to type-check and bundle the MVP, then `npm run preview` to serve `dist/`.
