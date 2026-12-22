---
name: "aula"
description: "An architectural watercolor and a room planner on warm ivory."
colors:
  paper: "#f6f3e8"
  ivory: "#f5f3eb"
  ink: "#111111"
  text: "#1c1a17"
  muted: "#66605a"
  accent: "#5a3a22"
  accent-hover: "#744d2f"
  accent-active: "#3f2817"
  accent-soft: "#c9a888"
  wash: "#f1e6d8"
  sky: "#d6e2e8"
  wood: "#c9b39a"
  line: "#e4ddd2"
  warning: "#b3261e"
  panel: "#fffef9"
  canvas: "#f3efe7"
typography:
  display:
    fontFamily: "Google Sans, sans-serif"
    fontSize: "clamp(3rem, 5.35vw, 6rem)"
    fontWeight: 400
    lineHeight: 1.05
    letterSpacing: "-0.04em"
  title:
    fontFamily: "Google Sans, sans-serif"
    fontSize: "1.125rem"
    fontWeight: 500
    lineHeight: 1.5
    letterSpacing: "-0.02em"
  body:
    fontFamily: "Google Sans, sans-serif"
    fontSize: "1rem"
    fontWeight: 400
    lineHeight: 1.5
  planner:
    fontFamily: "Google Sans, sans-serif"
    fontSize: "0.9375rem"
    fontWeight: 400
    lineHeight: 1.5
  label:
    fontFamily: "Google Sans, sans-serif"
    fontSize: "0.84375rem"
    fontWeight: 400
    lineHeight: 1.5
  link:
    fontFamily: "Google Sans, sans-serif"
    fontSize: "1.0625rem"
    fontWeight: 500
    lineHeight: 1.5
rounded:
  row: "4px"
  field: "5px"
  button: "6px"
  pill: "999px"
  search: "10px"
spacing:
  gap: "8px"
  inset: "clamp(18px, 1.8vw, 32px)"
  section: "24px"
  gutter: "clamp(28px, 6.3vw, 140px)"
components:
  button-primary:
    backgroundColor: "{colors.accent}"
    textColor: "{colors.panel}"
    rounded: "{rounded.button}"
    padding: "0 20px"
  button-primary-hover:
    backgroundColor: "{colors.accent-hover}"
  button-primary-active:
    backgroundColor: "{colors.accent-active}"
  button-start:
    backgroundColor: "{colors.accent}"
    textColor: "{colors.panel}"
    typography: "{typography.link}"
    rounded: "{rounded.pill}"
    padding: "0 32px"
  button-header:
    rounded: "{rounded.pill}"
  button-icon:
    width: "38px"
    height: "38px"
    rounded: "{rounded.button}"
  button-icon-hover:
    backgroundColor: "{colors.wash}"
    textColor: "{colors.accent}"
  nav-link:
    textColor: "{colors.ink}"
    typography: "{typography.link}"
    padding: "10px 0"
  dimension-field:
    textColor: "{colors.ink}"
    typography: "{typography.planner}"
    rounded: "{rounded.field}"
    height: "42px"
    padding: "0 10px"
  category-selected:
    backgroundColor: "{colors.wash}"
    textColor: "{colors.accent}"
    rounded: "{rounded.row}"
    padding: "9px 12px"
  view-selected:
    backgroundColor: "{colors.accent}"
    textColor: "{colors.panel}"
    rounded: "{rounded.row}"
    height: "32px"
  search-form:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.muted}"
    rounded: "{rounded.search}"
    padding: "10px 10px 10px 18px"
---

# aula design system

## Overview

**An architectural watercolor on warm paper**

The timber house sets the scale and warmth of the landing page. Open space separates the two-line invitation from the painted detail.

In the planner, the room takes the place of the illustration. Fine dividers and compact controls keep measurements, prices and furniture choices close to the plan.

- Black type on warm ivory
- Regular and medium Google Sans
- Walnut brown actions and pale sand selections

## Colors

Walnut brown marks primary actions, the current room view and selected furniture. A pale sand wash highlights the selected category. Brown and sand echo the timber house, while sky blue marks windows and selected text.

Warm paper surrounds the painting. The planner uses a slightly darker canvas between light panels. Near-black carries headings, values and body text, warm grey muted text carries units and notes, and a clear red signals invalid measurements, overlaps or excess cost, kept apart from the brown accent.

## Typography

**Type weights**

Use 400 for the invitation and reading text. Use 500 for planner headings and actions.

Google Sans covers the Russian interface and the ₸ sign.

The display size scales with the viewport. The planner uses tabular numerals so prices and dimensions stay aligned as they change.

**Language**

The interface reads in English or Russian. An EN and RU pill pair sits in the landing header and the planner header. The browser language picks the first language, and the choice is kept in this browser.

## Layout

The landing page has a header and one full-height hero. The invitation sits left of the 16∶9 watercolor on wide screens and above it on phones in portrait. The image fits inside its frame. Only the paper edges fade into the page.

On desktop, settings and recommendations flank the room. Search sits below the plan. At 980px and narrower the side panels open as drawers. At 640px and narrower the drawers open from the bottom with rounded top corners.

## Elevation & Depth

Fine borders separate flat panels and product rows. A soft shadow lifts the search field. A translucent backdrop dims the plan while a drawer is open.

## Shapes

Use compact corners on rows, fields and buttons. Start planning and the header's Estimate and Save project buttons are fully rounded pills. The search form has a wider curve. Icons use thin strokes with rounded caps and joins.

## Components

- **Navigation** pairs the supplied aula logo with a single Room Planner link that underlines on hover. The logo links home on both pages. Use the original square SVG at `frontend/public/aula.svg` for the logo and favicon.
- **Start planning** uses a taller, fully rounded primary button with text only. Reduced motion disables transitions and the invitation entrance.
- **Keyboard focus** uses a brown outline around links and buttons. Numeric fields and search outline the whole input group.
- **Room view** opens a new project empty. The 3D and 2D switch appears when WebGL 2 is available. Otherwise the editor opens in 2D.
- **Recommendations** show a preview, name, dimensions and price per row with a separate add button.

## Do's and Don'ts

- Do preserve the complete house and trees when resizing the watercolor.
- Do keep units visible beside room dimensions and budget values.
- Don't edit or recolor the supplied JPEG.
- Don't prefill a new room with sample furniture.
