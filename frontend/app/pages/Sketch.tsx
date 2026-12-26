import { useEffect, useState } from "react";
import { useI18n } from "../i18n";

/** A pencil study of the default room. The paper lifts once the planner mounts.
 * The brush mask reveals pigment from the same painting as the landing page. */
export function Sketch({ done }: { done: () => void }) {
  const { t } = useI18n();
  const [drawn, setDrawn] = useState(false);
  useEffect(() => {
    // Some engines don't dispatch animation events on mask children.
    const fallback = setTimeout(() => setDrawn(true), 750);
    return () => clearTimeout(fallback);
  }, []);
  return <div className="sketch" data-drawn={drawn} role="status" aria-label={t("Opening room…")}
    onAnimationEnd={e => { if (e.animationName === "lift-paper") done(); }}>
    <svg viewBox="0 0 360 260" fill="none" aria-hidden="true">
      <defs>
        <mask id="paint-strokes">
          <path pathLength="1" onAnimationEnd={() => setDrawn(true)} stroke="white" strokeLinecap="round" strokeWidth="50"
            d="M47 103Q176 22 234 52L47 143Q125 94 304 81L49 167L306 113L95 192L316 148L142 218L294 181L210 227" />
        </mask>
        <clipPath id="room-wash">
          <path d="M45 158V92L164 33L313 96V161L192 231Z" />
        </clipPath>
      </defs>
      <g mask="url(#paint-strokes)">
        <g clipPath="url(#room-wash)">
          <image href="/house.jpeg" x="-16" y="20" width="620" height="349" opacity=".55" />
          <path fill="#a0d5ec" opacity=".58" d="M45 92L164 33V99L45 158Z" />
          <path fill="#fffcf0" opacity=".65" d="M164 33L313 96V161L164 99Z" />
          <path fill="#d7b387" opacity=".55" d="M45 158L164 99L313 161L192 231Z" />
          <path fill="#fffdf6" opacity=".8" d="M66 94L129 63V101L66 133Z M97 157L159 125L236 157L175 192Z" />
        </g>
      </g>
      <g stroke="currentColor" strokeLinecap="round" strokeLinejoin="round">
        <path className="guide" pathLength="1" d="M20 170L196 82M137 88L340 172M164 12V134M16 144L227 248M151 253L339 146M29 100L197 17M143 24L339 107" />
        <path pathLength="1" d="M45 158V92L164 33L313 96V161L192 231L45 158L164 99V33M164 99L313 161M45 158V165L192 238L313 168V161M192 231V238" />
        <path pathLength="1" d="M66 133V94L129 63V101L66 133M98 78V117M66 99L129 68M72 91V130M255 137V85L287 99V150M282 148V102L255 90" />
        <path className="guide" pathLength="1" d="M79 141L225 211M115 123L260 190M146 108L294 172M164 99L45 158M48 95L165 37L313 100" />
      </g>
    </svg>
  </div>;
}
