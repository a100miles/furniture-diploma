import { useRef, useState } from "react";
import "./livingPicture.css";

/** Must match the transition in livingPicture.css. */
const FADE_S = 1.2;

/** A picture that comes alive once its video can play. The last frame of the video differs from
 * the first, so two copies take turns and dissolve into each other instead of jumping back.
 * Without video, or with reduced motion, the picture stays still. */
export function LivingPicture({ video, label, className }: { video: string; label: string; className: string }) {
  const lower = useRef<HTMLVideoElement>(null);
  const upper = useRef<HTMLVideoElement>(null);
  const [alive, setAlive] = useState(false);
  const [top, setTop] = useState(false);
  const [moving] = useState(() => !matchMedia("(prefers-reduced-motion: reduce)").matches);

  // The upper copy fades in over the lower one, then out again to reveal it.
  const handOver = (from: HTMLVideoElement, isTop: boolean) => {
    const next = isTop ? lower.current : upper.current;
    if (isTop !== top || !next?.paused || !(from.duration - from.currentTime < FADE_S + .3)) return;
    next.currentTime = 0;
    next.play().catch(() => {});
  };
  const copy = (isTop: boolean) => <video ref={isTop ? upper : lower} src={video} muted playsInline autoPlay={!isTop}
    preload={isTop ? "none" : "auto"} disablePictureInPicture tabIndex={-1} aria-hidden="true"
    data-shown={isTop ? top : alive}
    onPlaying={() => { setAlive(true); setTop(isTop); }}
    onTimeUpdate={e => handOver(e.currentTarget, isTop)}
    onEnded={e => handOver(e.currentTarget, isTop)} />;

  return <div className={`living-picture ${className}`} role="img" aria-label={label}>
    {moving && <>{copy(false)}{copy(true)}</>}
  </div>;
}
