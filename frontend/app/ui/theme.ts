import { useSyncExternalStore } from "react";
import { flushSync } from "react-dom";

// The dark theme is switched off for now: the navigation bar has no button for it, and index.html no longer applies the
// stored choice before the first paint. Every page opens light. The dark colours in base.css stay in use around a room
// shown at night.

export type Theme = "light" | "dark";

const KEY = "aula.theme";
/** The colour of the page, --paper in base.css, for the browser's own bars. */
const PAPER = { light: "#f6f3e8", dark: "#14232f" };

const page = document.documentElement;
const watching = new Set<() => void>();
const now = (): Theme => page.dataset.theme === "dark" ? "dark" : "light";

function apply(theme: Theme) {
  page.dataset.theme = theme;
  document.querySelector("meta[name=theme-color]")?.setAttribute("content", PAPER[theme]);
  watching.forEach(tell => tell());
}

/** Changes the theme of every page and remembers it. Day fades into night. */
export function setTheme(theme: Theme) {
  try { localStorage.setItem(KEY, theme); } catch { /* A private window: it lasts until the page is closed. */ }
  const calm = matchMedia("(prefers-reduced-motion: reduce)").matches;
  if (calm || !("startViewTransition" in document)) return apply(theme);
  (document as Document & { startViewTransition(change: () => void): void }).startViewTransition(() => flushSync(() => apply(theme)));
}

// Another tab changed it.
addEventListener("storage", event => { if (event.key === KEY && event.newValue) apply(event.newValue === "dark" ? "dark" : "light"); });

const watch = (tell: () => void) => { watching.add(tell); return () => { watching.delete(tell); }; };
export const useTheme = () => useSyncExternalStore(watch, now);
