import { lazy, Suspense, useEffect, useState } from "react";
import { Landing } from "./pages/Landing";
import { Sketch } from "./pages/Sketch";
import { useI18n } from "./i18n";
import { Painting, preparePainting } from "./ui/Painting";

const Planner = lazy(() => import("./pages/Planner"));
const inPlanner = () => /^\/planner\/?$/.test(location.pathname);

export function Application() {
  const { t } = useI18n();
  const [planner, setPlanner] = useState(inPlanner);
  const [drawing, setDrawing] = useState(false);
  useEffect(() => {
    document.title = planner ? t("Room Planner") + " · aula" : "aula";
  }, [planner, t]);
  useEffect(() => { void preparePainting().catch(() => {}); }, []);
  useEffect(() => {
    // Use a real navigation on history traversal so the editor can flush pending changes.
    const restore = () => location.reload();
    window.addEventListener("popstate", restore);
    return () => window.removeEventListener("popstate", restore);
  }, []);

  if (!planner) return <Landing start={event => {
    if (event.button || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    history.pushState(null, "", event.currentTarget.href);
    window.scrollTo(0, 0);
    setDrawing(!matchMedia("(prefers-reduced-motion: reduce)").matches);
    setPlanner(true);
  }} />;

  return <>
    <Suspense fallback={drawing ? null : <div className="opening"><Painting label={t("Opening room…")} /></div>}>
      <Planner />
    </Suspense>
    {drawing && <Sketch done={() => setDrawing(false)} />}
  </>;
}
