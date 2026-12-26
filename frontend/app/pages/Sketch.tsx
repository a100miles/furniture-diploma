import { useEffect, useState } from "react";
import { useI18n } from "../i18n";
import { Painting } from "../ui/Painting";

/** The sheet between the landing page and the planner. A watercolour of a room paints itself,
 * and the paper lifts once the planner is mounted. */
export function Sketch({ done }: { done: () => void }) {
  const { t } = useI18n();
  const [painted, setPainted] = useState(false);
  useEffect(() => {
    // Never keep the planner covered, even if the painting cannot load.
    const fallback = setTimeout(() => setPainted(true), 2800);
    return () => clearTimeout(fallback);
  }, []);
  return <div className="sketch" data-painted={painted}
    onAnimationEnd={e => { if (e.animationName === "lift-paper") done(); }}>
    <Painting label={t("Opening room…")} onPainted={() => setPainted(true)} />
  </div>;
}
