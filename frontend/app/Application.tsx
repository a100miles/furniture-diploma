import { lazy, Suspense, useEffect, useState, type MouseEvent } from "react";
import { flushSync } from "react-dom";
import { About } from "./pages/About";
import { Landing } from "./pages/Landing";
import { Sketch } from "./pages/Sketch";
import { useI18n } from "./i18n";
import { Painting, preparePainting } from "./ui/Painting";

const Planner = lazy(() => import("./pages/Planner"));
const here = () => /^\/planner\/?$/.test(location.pathname) ? "studio" : /^\/about\/?$/.test(location.pathname) ? "about" : "home";

/** Most visits never see it: the painting only starts if the planner takes a moment to arrive. */
function Opening() {
  const { t } = useI18n();
  const [slow, setSlow] = useState(false);
  useEffect(() => {
    const timer = setTimeout(() => setSlow(true), 400);
    return () => clearTimeout(timer);
  }, []);
  return <div className="opening">{slow && <Painting label={t("Opening room…")} />}</div>;
}

export function Application() {
  const { t } = useI18n();
  const [page, setPage] = useState(here);
  const [drawing, setDrawing] = useState(false);
  useEffect(() => {
    document.title = page === "home" ? "aula" : (page === "studio" ? t("Room Planner") : t("About us")) + " · aula";
  }, [page, t]);
  useEffect(() => { if (page !== "studio") void preparePainting().catch(() => {}); }, [page]);
  useEffect(() => {
    // Use a real navigation on history traversal so the editor can flush pending changes.
    const restore = () => location.reload();
    window.addEventListener("popstate", restore);
    return () => window.removeEventListener("popstate", restore);
  }, []);

  const open = (event: MouseEvent<HTMLAnchorElement>) => {
    if (event.button || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    history.pushState(null, "", event.currentTarget.href);
    const calm = matchMedia("(prefers-reduced-motion: reduce)").matches;
    const change = () => {
      window.scrollTo({ top: 0, behavior: "instant" });
      setDrawing(here() === "studio" && !calm);
      setPage(here());
    };
    // One page fades into the other; the studio has an opening of its own.
    if (calm || here() === "studio" || !("startViewTransition" in document)) change();
    else (document as Document & { startViewTransition(change: () => void): void }).startViewTransition(() => flushSync(change));
  };
  if (page === "home") return <Landing open={open} />;
  if (page === "about") return <About open={open} />;

  return <>
    <Suspense fallback={drawing ? null : <Opening />}>
      <Planner />
    </Suspense>
    {drawing && <Sketch done={() => setDrawing(false)} />}
  </>;
}
