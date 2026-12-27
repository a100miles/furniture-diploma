# aula frontend

Use Node.js 20 or newer. Run these commands from `frontend/`.

```sh
npm ci
npm run dev
```

Open the URL printed by Vite. The landing page links to `/planner`. Development proxies `/aula-api` and `/api` to the [Go core](../core) on port 8080, which forwards to the [AI service](../docs/ai-service.md#10-running-locally). To launch the full stack after installing dependencies and model files, run `.venv\Scripts\python.exe -m ai.dev` from the repository root. Use `VITE_AI_URL=off` for a standalone demo. Production builds use the demo unless you set `VITE_AI_URL` to the core's URL before building. Static hosts need an `index.html` fallback for `/planner` and `/about`.

The original proof of concept still runs at `/prototype.html` in development with the [Go core](../README.md#setup-and-running). Its React entry and screens remain in `src/`. The production build includes only the new entry.

## Trying the planner

The initial room is 5 × 4 m. Dimensions accept 1–50 metres. In **Find furniture**, choose **Catalogue** for a quick search by name, kind, colour, material and price, or **AI search** for whole sentences, including needs without a furniture name ("somewhere to put my books"). The store menu shows indexed catalogues. Mebel.kz is the default. LifeDeco.kz is a smaller second snapshot. Each listing has its own collection date and seller link. Confirm the current price and stock before buying. **Demo** uses illustrative products and prices.

Select a product for details or use its plus button. Drag a piece in 3D or 2D, or select it in the room list and use the arrow keys. Each step moves 5 cm, or 25 cm while holding Shift. R rotates right and Shift+R rotates left by a quarter turn. Delete removes the piece and Escape clears selection. Overlapping pieces are flagged. WebGL 2 enables the 3D view. The floor plan works without it.

Drag empty space in 3D to turn or tilt the camera, or use the turn buttons for 45° steps. Pan with Shift-drag, right-drag, the hand tool or two fingers. Pinch or scroll over a detail to zoom. In 2D, drag empty space to pan. **Expand room** hides the panels and search bar. On phones, drag down the drawer heading to close it.

Open **View settings** (the layers icon) to choose **Cutaway**, **Low walls** or **Full walls**. In apartments, **Room only** isolates the current room and **Labels** hides or shows room names. **Reset view** restores the original framing. The same menu offers **Watercolor** and a choice of **Simple** or **ABO** models when installed. The default view shows plaster and real wood grain from the [credited ABO texture](public/textures/credits.txt).

With at least one window, open **Window light** in **View settings**. **Direction** turns the rays relative to each windowed wall. **Height** raises or lowers the light, and **Reset** restores the initial angles. The project remembers the lighting, watercolor and model preferences. Editing panes or moving furniture changes the light and shadows, including for windows on the cutaway walls. This is an illustrative preview with one light per windowed wall.

Try “a beige sofa and a coffee table under 300 000 tenge”. Reply to clarifying questions or use **Refine this search** to change a request. Enter submits and Shift+Enter starts a new line. **Add set to room** places pieces that were checked together. The furniture budget accounts for items in all rooms.

New rooms have a door and window. Use **Arrange** for automatic placement or **Arrange room** to enter a preference such as “Put the sofa on the right wall and the coffee table in front of it.” An empty room returns product suggestions for review. An occupied room keeps the current pieces and offers **Undo** after moving them. The local solver checks bounds, door swings, window clearance and overlaps. Choose a style in Room settings to change the generic ABO models.

**Floor plan analyzer** in Room settings accepts PNG, JPEG and WebP plans. Select one detected room or drag inside its walls. With the AI service configured, a DeepFloorplan CNN recognises rooms, doors and windows. Room sizes printed on the plan are read with OCR, otherwise the size is estimated from doorways; check it against a measured wall ([details](../docs/ai-service.md#9a-floor-plan-recognition-cnn)). Without the service, the image stays in the browser: enter a measured width, check the length and entrance, and optionally select a wall for a centred window. For a single room, choose a store and enter your preferences to preview a layout using listings from that store. The demo catalogue remains available. Applying the preview replaces the current room. Undo restores the previous project until the next edit.

**Whole apartment** uses wall detection, printed sizes and doorway estimates to build the flat. Check the overlay, correct the width using a known measurement and choose a room. A label or **Room to furnish** switches rooms. Measurements can be trimmed to stay inside walls. Angled walls, unlabelled passages and alcoves can be missed.

**Estimate** covers wall and ceiling painting, laminate and skirting work. It separates materials, labour and furniture. Change any rate, then choose **Apply prices** to save it with the project. Refer to [the cost assumptions](../docs/ai-service.md#finish-estimate) before using the total.

Open **My projects** from the landing page or click the project name in the planner. Create, rename, duplicate, open or delete projects here. **Save project** names an untitled room or saves the current design immediately. Changes autosave after a short pause and on leaving the page. Reopening the planner restores the last open project, including all rooms, furniture placements, listing snapshots, style, budget and applied estimate rates. A previous single-room save is imported on first write. Its original data remains as a migration backup.

Projects live in this browser at the current origin. Switching browsers, devices, hostnames or ports opens a separate project list. Clearing site data removes local saves. If browser storage fills up, a warning appears in the scene. If another tab has changed the same project, use **Save a copy** to retain both versions.

**Dark theme.** Switched off for now: every page opens light, and the navigation bar has no button for it (see `app/ui/theme.ts`). In the 3D view the moon button still shows the room at night or by day ([how the light works](../docs/room-view.md#light)).

## Integration boundaries

| Area | Current implementation and next step |
| --- | --- |
| Routing and composition | `app/main.tsx` and `app/pages/` use standard links and load the planner separately. Shared controls live in `app/ui/`. All stylesheets are global, so give a new class a name that no other page uses. |
| Editor | `app/state/` owns selections, edits and placement. It shares room types, footprint checks and snapping with `src/lib/`. The editor uses metres and floor-centred item coordinates. |
| Discovery | Two tasks and a search method selector. **AI search**: `app/services/ai.ts` and `app/state/useDiscovery.ts` call `/v1/recommendations` with cancellation and stale-response protection; `app/features/AiDiscovery.tsx` shows its states and results. **Catalogue**: `app/state/useCatalog.ts` and `app/features/CatalogDiscovery.tsx` browse the marketplace snapshot through `/v1/catalog`, without the language model. **Demo**: `app/services/catalog.ts` keeps the 12 demo fixtures and keyword filter for offline use. `app/services/listing.ts` validates marketplace products. |
| Room | `app/services/openings.ts` and `app/features/Openings.tsx` edit doors and windows per wall, with the same door squares and window rule (only pieces lower than the sill in front of a window) in the editor and in requests. **Arrange** in the workspace lays out every piece through `/v1/layout`, applies it only if all pieces fit and pass the planner's checks, and offers Undo. |
| Projects | `app/services/projects.ts` validates projects and listing snapshots. `app/services/projectStore.ts` handles local storage and migration. Sample IDs (`oslo`) and catalogue IDs (`mebel_kz:296368`) never collide. Replace the local adapter with project endpoints later. |
| Visualization | `app/features/room/` shares placements between React Three Fiber and the floor plan. `model.ts` draws parametric shapes. `npm run models` installs 171 small generic models from Amazon Berkeley Objects (CC BY 4.0, credited in the view): furniture that the 3D view scales to each product's size, labelled as generic, with **Simple / ABO** to switch ([details](../docs/ai-service.md#9-frontend-integration)). Product-specific models remain open. `Shell.tsx` cuts doors and windows into the visible walls and marks those in the hidden walls on the floor. Sunlight is a visual cue only. |

## Assets and checks

The owner-supplied `public/house.jpeg` is unchanged. Its SHA-256 is `24ea1d6f62a788f70565bbde2dcb3d038d7b288573256ec1f7eab197f35acde9`. `public/hero_video.mp4`, also supplied by the owner, animates that picture on the main page. `app/ui/LivingPicture.tsx` plays it muted and dissolves the end into the start; the still picture shows while it loads and for visitors who prefer reduced motion. `app/assets/scenery.webp` carries the picture's sky and grass out over the whole page; `scripts/extend-picture.py` makes it from pieces of the picture itself, and `sky.webp` too, the blue around the example room.

The second part of the main page (`app/pages/Possibilities.tsx`) is a sentence that furnishes a room, by scrolling or by clicking its words. The meadow of the first part runs out in the blue of the sky, on which a white sheet lies. There, scrolling draws the empty room, paints it, and then tells the story, which hangs on the wall in paper frames (`.framed`). The long lines are SVG paths, `pencilled` in `app/ui/roomScene.ts`. The same file draws everything else with WebGL 2. The empty room and each piece of furniture with its shadow are separate pictures in `app/assets/room/`. Each picture holds two sheets: the paint above, the ink lines below. `flow.webp` tells when the paint reaches a point of the empty room. Near pieces follow the mouse a little more than far ones (`NEAR`), which gives the flat pictures depth. Without WebGL 2 the lines and then the paint fade in. The names, sizes and prices in `items` are real Mebel.kz listings from the snapshot of 23 October 2026. `app/assets/wash-*.webp` are the brush strokes behind the words.

The pictures of the room are made by a script, so change the script and not the pictures: `scripts/paint-example.py` paints the room and its furniture from `scripts/example-room/`, which was cut by hand from two owner-supplied AI-generated pictures of one room. `scripts/paint-edge.py` makes the edge of the meadow, the grain of the paper, the soft border of the house picture and the ragged outline of the frames.

On a first visit Chrome has to prepare every new kind of drawing, and the page stands still meanwhile. That is why some things on the main page are made in a roundabout way: soft edges come from `app/assets/feather.webp` and not from CSS gradients, the canvas rounds its own corners, the room is only prepared once the page runs smoothly, and the last button does not grow from zero. Measure a first visit, not a reload, before you change them.

Colours are variables in `app/base.css`, with a second set for a room shown at night and for the dark theme: use them instead of fixed colours in new styles. The pictures have no dark copies. On the main page the day painting is multiplied by the light of the moon and of its own windows (`app/assets/night.svg`, drawn by `scripts/paint-night.py`). The shader of the example room does the same, and its paper lamp comes on with the last sentence. The loading picture becomes a chalk drawing with a CSS filter.

Windows draws scrollbars with arrows in a strip of their own. There `app/ui/ScrollSlider.tsx` hides the one of the page and lays a slider over the page instead; in the panels only the slider is left. Phones, Macs and visitors with forced colours keep the scrollbars of their system.

The cookie prompt of the main page (`app/ui/CookiePrompt.tsx`) is a placeholder. It keeps the answer in this browser (`aula.cookies`), the site sets no cookies, and nothing reads the answer yet.

The About page (`app/pages/About.tsx`) is off the site for now: it has no address in `app/Application.tsx` and no icon in `app/ui/NavBar.tsx`. It shows the team as a floor plan (`app/pages/TeamPlan.tsx`). Its numbers come from the [AI service guide](../docs/ai-service.md) and the [interview findings](../docs/relevance-evidence.md). Change them here when those documents change.

Product previews in `public/furniture/` are local WebP renders of the sample Three.js models. Fonts are bundled from Fontsource: Instrument Serif for the main headline and Poppins for the interface, with M PLUS U in the footer and Space Mono for the measures of the example room. Neither has Cyrillic, so Cormorant Garamond and Google Sans draw Russian and Kazakh. Icons use monochrome SVG outlines.

Run `npm test` for geometry, filtering, persistence, doors and windows, arrangement, AI client, catalogue and generic-model checks. With the Go core and AI service running, `AULA_LIVE_AI_URL=http://127.0.0.1:8080 npx vitest run app/services/ai.live.test.ts` checks the live integration. Run `npm run build` to type-check and bundle the MVP, then `npm run preview` to serve `dist/`.
