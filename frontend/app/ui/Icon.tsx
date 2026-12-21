import type { ButtonHTMLAttributes } from "react";

const paths = {
  arrow: "M3 12h18m-7-7 7 7-7 7",
  back: "M21 12H3m7-7-7 7 7 7",
  up: "M12 21V3m-7 7 7-7 7 7",
  plus: "M5 12h14M12 5v14",
  minus: "M5 12h14",
  close: "m5 5 14 14M19 5 5 19",
  fit: "M3 9V4h5m8 0h5v5m0 6v5h-5M8 20H3v-5",
  rotate: "M19 10a7.5 7.5 0 1 0 0 6m0-12v6h-6",
  remove: "M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7",
  panel: "M3 4h18v16H3zM14 4v16",
  filters: "M3 7h4m4 0h10M3 17h10m4 0h4M7 4v6h4V4zM13 14v6h4v-6z",
  sofa: "M5 11V7q0-3 3-3h8q3 0 3 3v4M4 18v2m16-2v2M2 12a2 2 0 0 1 4 0v2h12v-2a2 2 0 0 1 4 0v4q0 2-2 2H4q-2 0-2-2z",
  search: "M17 10.5a6.5 6.5 0 1 1-13 0 6.5 6.5 0 1 1 13 0ZM15.3 15.3 21 21",
  check: "m4 12 5 5L20 6",
  arrange: "M4 4h7v9H4zM13 4h7v5h-7zM13 11h7v9h-7zM4 15h7v5H4z",
};

type Glyph = keyof typeof paths;

export function Icon({ name, size = 20 }: { name: Glyph; size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" aria-hidden="true"
      stroke="currentColor" strokeWidth="1.65" strokeLinecap="round" strokeLinejoin="round">
      <path d={paths[name]} />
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
