# The 3D room

How the planner builds and draws a room. The code is in [`frontend/app/features/room`](../frontend/app/features/room).

## Building

A single room and a whole apartment become the same description, `Building` ([`building.ts`](../frontend/app/features/room/building.ts)): boxes of wall, places of doors and windows, skirting and floors. Openings are real holes. A window leaves wall below and above it, a door leaves a lintel, and an open side leaves nothing.

[`architecture.ts`](../frontend/app/features/room/architecture.ts) turns the description into geometry, one mesh per material:

| Part | What is modelled |
|---|---|
| Walls | 20 cm for a room, the thickness on the plan for an apartment, with closed corners |
| Doors | Lining, stops, casings on both faces, a two-panel leaf standing ajar, hinges, handles, lock plates |
| Windows | Frame set back in the wall, one to four sashes by width, a transom in windows 1.5 m or taller, handles, sill boards inside and outside, glass that only reflects |
| View | A landscape behind the glass that shifts as the view turns |

**Interior walls** ([`walls.ts`](../frontend/app/services/walls.ts)) are 10 cm partitions along the width or the length of the room, with up to three doors each. The cutaway view always lowers them, because they would hide what is behind them.

**Cutaway.** Every vertex knows which side of the room its wall is on. The vertex shader lowers the walls on the viewer's side, so turning the view rebuilds nothing. The cut shows in one flat colour, like a section on a drawing, and a window in a lowered wall leaves a blue strip.

## Editing walls

**Walls** in the toolbar lowers the walls and shows what can be taken hold of, in 3D and on the plan. The same change is possible in numbers under **Interior walls** in the room settings.

| Action | Result |
|---|---|
| Drag an interior wall, or press the arrow keys | It moves on a 5 cm grid and takes its doors along |
| Drag one of its ends | It gets longer or shorter. Ends stick to walls closer than 12 cm |
| **+ Wall**, door, turn, delete | Up to 8 walls. A new one goes where it touches the fewest pieces |
| Drag an outer wall | The room gets larger or smaller from that side. Everything else keeps its place |
| Delete an outer wall | An open side, without the wall's doors and windows. **Put this wall back up** closes it |

In an apartment the outer walls follow the floor plan. A wall to another room can be taken down, and then it is gone in both rooms.

A wall cannot stand in a door's swing, within 30 cm of a window or on another wall. Pieces that end up in a wall are marked, and a dragged piece stops beside it. The layout solver, the checks in the Go core, the estimate and saved projects all know about interior walls. **Undo** and **Redo** (Ctrl+Z, Ctrl+Shift+Z) cover every change to the project, 80 steps back.

## Light

- **Sun:** enters through the windows only. An invisible roof and the full-height walls cast its shadow even where the view cuts them away.
- **Sky:** light from the open top of the model.
- **Reflections:** a small synthetic room, prefiltered once.
- **Tone mapping:** Khronos PBR Neutral, which keeps furniture close to its catalogue colour.

While the view moves, one frame is drawn with an estimate of the sky. When it rests for 0.11 s, [`pipeline.ts`](../frontend/app/features/room/pipeline.ts) draws 64 frames with a slightly different sun, sky direction and pixel position, and averages them. That gives soft shadows, shading in corners and clean edges, and then nothing is drawn until something changes. Watercolor is the same picture with another last step.

**After dark.** The moon button shows the room at night. Without a choice the room follows the theme of the page, which is always light for now, and the project remembers a choice. The moon shines through the same windows as the sun, dimmer and blue. The room gets a warm light in the middle of its ceiling, one for every part that interior walls close off. A pendant takes the place of that light, and **Ceiling light** in the view settings switches it off. Floor and table lamps shine from the bulb of their model ([`lamps.ts`](../frontend/app/features/room/lamps.ts)), and their shades glow around it. The five strongest lamps count.

While the view moves, only the strongest lamp casts shadows. At rest the 64 frames visit the lamps in turn, each time at another point of the shade, so that every lamp gets a soft shadow for the price of one. Brightness is chosen by eye, not measured: a ceiling light has 4 candela plus 0.6 for every square metre.

## Materials

Floors, veneer and plaster are CC0 textures from Poly Haven and ambientCG ([list](../frontend/public/textures/credits.txt)). Each floor covering knows the real size of its picture, so a board is as wide in the room as in the shop.

**Choosing a floor.** **Floor** in the toolbar opens 13 coverings in three groups. Pointing at one shows it in the room, and choosing it keeps it for this room. The old floor stays until the new pictures have loaded. The plan draws the covering at its real scale. A room starts with oak, a kitchen or a bathroom from a floor plan with tiles. The estimate prices laminate for wood floors only.

## Loading

The room is shown once walls, floors and models are ready, or after 7 seconds with simple shapes for what is missing. Shaders compile in the background. If the browser refuses WebGL 2, the planner continues in 2D.
