import type { ButtonHTMLAttributes } from "react";

const paths = {
  home: "M2.6 11.8Q8 7.6 12.2 3q4 4.6 9.3 8.4M5.3 9.8 5 20.8Q12 20.1 19 20.6L18.6 9.3M9.8 20.3 10 13.7l4.3-.2.1 6.8",
  about: "M21.2 12C21.6 24 3 24 2.8 12.2S20.8 0 21.2 12ZM10.3 11.2l1.9-.3-.3 6.2m-1.8.2 3.8-.1M11.9 7.2h.1",
  cookie: "M12.9 3.1Q12.3 6.7 15.6 7.4 15.9 11 20.9 11 21.5 21.2 12 20.9 3 20.5 3.1 11.9 3.5 3.5 12.9 3.1ZM8.6 9.4h.1M12.3 12.8h.1M8.2 14.9h.1M13.4 17.2h.1M17 14.6h.1",
  folder: "M3 19.5 2.4 5Q5 4 9 4.3l2.7 2.9 9-.3.3 3M3 19.5 5.6 10Q15 9 22 9.6l-2.5 10L3 19.5Z",
  save: "M3 4Q9 3 16 3.5l5 5-.6 12L3 21ZM7 4v5l8-.2.4-5M7 20l.4-7L17 13v7",
  copy: "M8 8l12.5-.5-.4 13-12 .5ZM4 16l-.5-12L15 3v1.5",
  down: "M5 9q4 3 7 6l7-6.5",
  hand: "M7 13 6 6q1-3 3-.7l1 5-.3-7q1.4-2.4 3 .3l.3 6-.1-5q2-2 3 .4l.5 6 .3-3.5q2-2 2.9 1l.2 6Q20 22 13 22q-4 0-6.5-3.5L2.8 13q.2-3.5 4.2 0Z",
  layers: "M2 8 11.8 2.7Q17 5 22 8l-10 5ZM2.3 12.3l9.7 5 9.5-5.3M2 16.1q4 2.6 10 5.2l9.8-5",
  quote: "M4.8 3.3Q12 2.7 19 3l.5 17.7L5 21ZM9 7h6M9 11h1m4 0h1m-6 4.5h1m4-.5h1",
  external: "M5 19Q11 12 19 5M8 5l11-.4-.2 11",
  arrow: "M2.5 12.6Q13 11.6 21 12M13.8 5Q18 8 21 12l-7 6.8",
  back: "M21 11.6Q10 12.5 3 12m7-7-7 7q3 4 7 7",
  up: "M12.2 21Q11.6 10 12 3M5 10l7-7q3 2.4 7 7",
  plus: "M4 12.4Q12 11.6 20 12M11.7 4q.8 9 .2 16",
  minus: "M4 12.4Q12 11.5 20 12",
  close: "M4.8 5.2Q11 11 19 19M19.5 4.9 5.3 19.3",
  expand: "M10 3.4 4 4l-.4 6M15 4l5.5-.3v6M3.8 15v5.4l6-.4M15 20l5.3.5-.2-6M4 4l5 5m6 0 5-5M4 20l5-5m6 .3 5 4.7",
  shrink: "M4 9h5L9.4 4M15 4v5.3l5-.3M9 20l-.2-5H4m11 5v-5.3l5 .5M4 4l5 5m6 0 5-5M4 20l5-5m6 0 5 5",
  fit: "M3 9l.5-5L9 3.5m6 .4h6l-.3 5.4m.3 5.5-.5 5.2-5 .4M9 20H3l.2-5.3",
  rotate: "M20 9.7C17 .4 4 2 3.8 12S17 23 20 15.8M20.3 3.5l-.2 6.3-6.3.4",
  remove: "M3.4 6.4Q11 5.6 21 6M9 6l.2-3H15v3M5 6l1.4 15q7 .3 11.7-.5L19 6M10 10l.4 7m4-7-.4 7",
  panel: "M3.1 4.3 21 4l-.4 15.4L3 20ZM14.4 4 14 19",
  filters: "M3 7.3 7 7m4 0 10-.2M3 17h10m4-.3 4-.2M7 4v6h4V4zM13 14v6h4l.3-6z",
  sofa: "M5 11V7q0-3 4-3l6-.2q4 .1 4 3v4M4 18v2m16-2v2M2 12q2-4 4 0v2q6-.6 12 0v-2q2-4 4-.2l-.3 4.7Q21 18 19 18L4 18.5Q2 18 2 16Z",
  search: "M17.3 10C17 1 3.7 1.5 3.3 10.5S18 20 17.3 10ZM15.4 15.7l6 5.5",
  check: "M3 12.3q3 2 6 5.3L20.5 5.7",
  todo: "M4.2 4.6Q12 3.8 19.6 4.3L20 19.6Q12 20.3 4.5 19.8Z",
  done: "M18.8 11.8 19 19.6Q12 20.3 4.5 19.8L4.2 4.6Q10 4 15.2 4.2M8 10.6q2.4 1.6 4.2 4.2Q16 7.8 22 3",
  arrange: "M3.7 4 11 3.7V13H4zM14 4h6.5L20 9h-6zM14 12l6-.3V20h-6zM4 16h7v4l-7 .4z",
  brush: "M9 13c1-3 8-11 11-11a1 1 0 0 1 1 1c0 3-7 10-10 12M9 13c-3-1-5 1-5 4 0 2-1 3-2 4 5 1 10-1 9-6z",
  write: "M3.5 4.5 13 4M4 9l6-.2M4 14h3m3 6 1-4L19 7l3 3-8 9-4 1zm7-11 3 3",
  plan: "M3 3.5Q12 2.8 21 3l-.4 17.5L3 21ZM12 3v7m0 4-.2 7M12 10h5m4 0h-1M3 14h5",
  undo: "M8.6 3.6 3.2 8.4l5.6 4.8M3.6 8.5Q11 7.6 15.4 8.2q5.6 1 5.4 6.2-.4 5.4-6.4 5.8l-4.2.1",
  redo: "M15.4 3.6l5.4 4.8-5.6 4.8M20.4 8.5Q13 7.6 8.6 8.2q-5.6 1-5.4 6.2.4 5.4 6.4 5.8l4.2.1",
  walls: "M3 5.4Q12 4.6 21 5l-.2 14.2Q12 20 3.2 19.4ZM3 10.2q9-.5 17.8 0M3.2 14.8q9 .4 17.6-.1M12 5.1l.1 5M7.6 10.3l.1 4.5m8.7-4.6-.1 4.5M12 14.9l.1 4.8",
  floor: "M7.2 5.2Q14 4.7 21.6 5.2L17 18.9Q9.8 19.4 2.4 18.8ZM12.1 5 7.3 19M16.9 5 12.2 19.1M5 11.8l4.7.1M13.9 14.1l4.7-.1M10.5 9.6l4.8.1",
  lamp: "M8.4 3.4Q12 3 15.5 3.3L18.9 11.2Q12 11.8 5 11.3ZM12 11.7l-.1 8.6M7.4 20.7Q12 20 16.9 20.5M9.3 13.6l-.1 2.4",
  door: "M5.6 21 5.4 3.4Q12 2.8 18.4 3.2L18.6 21M2.6 21.1q9-.5 18.9 0M14.6 12.3h.1",
  moon: "M20.3 14.3Q18 20.9 11.4 20.6C2 19.9 1.2 7 9.9 3.6 7.9 10.6 12.7 16 20.3 14.3Z",
  sun: "M17 12c0 7-10 6.4-10 0S17 5 17 12ZM12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5",
};

type Glyph = keyof typeof paths;

export function Icon({ name, size = 22 }: { name: Glyph; size?: number }) {
  return (
    <svg className="ink-icon" width={size} height={size} viewBox="0 0 24 24" fill="none"
      aria-hidden="true" strokeLinecap="round" strokeLinejoin="round">
      <path d={paths[name]} stroke="currentColor" strokeWidth={1.8} />
    </svg>
  );
}

type IconButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & { icon: Glyph; label: string };

export function IconButton({ icon, label, className = "", ...props }: IconButtonProps) {
  return (
    <button type="button" className={`icon-button ${className}`} aria-label={label} title={label} {...props}>
      <Icon name={icon} />
    </button>
  );
}
