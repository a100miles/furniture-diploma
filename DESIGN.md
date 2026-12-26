---
name: "aula"
description: "An architectural watercolor and a room planner on warm ivory."
colors:
  paper: "#f6f3e8"
  ivory: "#f1f6f9"
  ink: "#142b3b"
  text: "#233e50"
  muted: "#506779"
  accent: "#255f83"
  accent-hover: "#184e72"
  accent-active: "#113b59"
  accent-soft: "#93bcd4"
  wash: "#daedf8"
  sky: "#bddff2"
  wood: "#c9b39a"
  line: "#d3e1e9"
  warning: "#a52c27"
  panel: "#fcfdfd"
  canvas: "#e5f1f8"
typography:
  display:
    fontFamily: "Noto Serif Display, Georgia, serif"
    fontSize: "clamp(3rem, 5.95vw, 6.75rem)"
    fontWeight: 400
    lineHeight: 1.11
    letterSpacing: "0"
  title:
    fontFamily: "Google Sans, Inter Variable, sans-serif"
    fontSize: "1.125rem"
    fontWeight: 500
    lineHeight: 1.5
    letterSpacing: "-0.02em"
  body:
    fontFamily: "Google Sans, Inter Variable, sans-serif"
    fontSize: "1rem"
    fontWeight: 400
    lineHeight: 1.5
  planner:
    fontFamily: "Google Sans, Inter Variable, sans-serif"
    fontSize: "0.9375rem"
    fontWeight: 400
    lineHeight: 1.5
  label:
    fontFamily: "Google Sans, Inter Variable, sans-serif"
    fontSize: "0.84375rem"
    fontWeight: 400
    lineHeight: 1.5
  link:
    fontFamily: "Google Sans, Inter Variable, sans-serif"
    fontSize: "1.0625rem"
    fontWeight: 500
    lineHeight: 1.5
rounded:
  row: "4px"
  field: "9px"
  button: "10px"
  pill: "999px"
  search: "18px"
spacing:
  gap: "8px"
  inset: "clamp(16px, 1.55vw, 28px)"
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
    height: "38px"
  search-form:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.muted}"
    rounded: "{rounded.search}"
    padding: "8px 8px 8px 18px"
---

# aula design system

## Overview

**An architectural watercolor on warm paper**

The timber house sets the scale and warmth of the landing page. Open space separates the two-line invitation from the painted detail.

## Colour and material

Keep the supplied watercolor and warm paper on the landing page. Carry the sky into the planner canvas, with blue ink for text, deep blue actions and pale blue selections. Reserve red for invalid placements, errors and budget overruns. Use translucent white with a light blur on floating tools. Keep settings and long catalogue lists opaque. Use single-color outline icons. Use a solid blue fill with white lettering on primary actions and selected camera tools. Preserve clear outlines in high contrast mode.

## Typography

Use Noto Serif Display for the hero headline and Google Sans for the rest of the interface. Use tabular figures for measurements and prices. The interface opens in English.

## Layout and interaction

- Keep the aula cube and full watercolor visible. Place the invitation to the left on wide screens and above the painting on portrait screens.
- Start planning draws a short room study while loading the planner. Skip the drawing when reduced motion is requested.
- Let users collapse either desktop panel. At 980px and below, use drawers. At 640px and below, open them from the bottom.
- Keep camera tools together and show furniture actions only with a selection. The layers menu contains lighting, model and wall settings. Support a 2D plan when WebGL 2 is unavailable.
- Use the project name and folder icon to open the project list. Identify each save with a scale drawing, room size or count and budget.
- Keep focus outlines visible on buttons, form fields and links.

## Do's and Don'ts

- Do preserve the complete house and trees when resizing the watercolor.
- Do keep units visible beside room dimensions and budget values.
- Don't edit or recolor the supplied JPEG.
- Don't prefill a new room with sample furniture.
