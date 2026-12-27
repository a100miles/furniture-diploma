import { useEffect, useId, useRef, useState, type AnchorHTMLAttributes } from "react";
import "./glass.css";

const BEND = 34;                                          // how far the rim shifts what lies behind it, in pixels

/** How a rounded piece of glass bends light: red moves the view sideways, green up and down, and grey leaves
 * it alone. Only the rounded rim bends; the flat middle is clear. */
function lens(width: number, height: number, corner: number) {
  const canvas = Object.assign(document.createElement("canvas"), { width, height });
  // Not drawn on the graphics card: fetching it from there would hold up the page while it loads.
  const context = canvas.getContext("2d", { willReadFrequently: true });
  if (!context) return "";
  const image = context.createImageData(width, height);
  const radius = Math.min(corner, height / 2), rim = radius * .8;
  for (let y = 0, i = 0; y < height; y++) for (let x = 0; x < width; x++, i += 4) {
    // From the nearest point of the flat middle to this pixel.
    const dx = x + .5 - Math.min(Math.max(x + .5, radius), width - radius);
    const dy = y + .5 - Math.min(Math.max(y + .5, radius), height - radius);
    const far = Math.hypot(dx, dy) || 1;
    const into = Math.min(Math.max((far - radius + rim) / rim, 0), 1);
    const bend = 1 - Math.sqrt(1 - into * into);          // the slope of a round edge
    image.data[i] = 127.5 - 127.5 * dx / far * bend;
    image.data[i + 1] = 127.5 - 127.5 * dy / far * bend;
    image.data[i + 2] = 127;
    image.data[i + 3] = 255;
  }
  context.putImageData(image, 0, 0);
  return canvas.toDataURL();
}

/** A link shaped like a drop of clear glass. Chromium bends the page behind its rim; other browsers
 * cannot run such a filter on a backdrop, so there it is only blurred. */
export function GlassLink({ children, className = "", ...props }: AnchorHTMLAttributes<HTMLAnchorElement>) {
  const link = useRef<HTMLAnchorElement>(null);
  const id = "glass" + useId().replace(/\W/g, "");
  const [shape, setShape] = useState({ width: 0, height: 0, map: "" });
  useEffect(() => {
    if (!("chrome" in window) || !link.current) return;
    const watch = new ResizeObserver(([entry]) => {
      const { inlineSize, blockSize } = entry.borderBoxSize[0];
      const width = Math.round(inlineSize), height = Math.round(blockSize);
      setShape(old => old.width === width && old.height === height || !width || !height ? old : { width, height, map: lens(width, height, parseFloat(getComputedStyle(entry.target).borderTopLeftRadius)) });
    });
    watch.observe(link.current);
    return () => watch.disconnect();
  }, []);
  const { width, height, map } = shape;
  return <a ref={link} className={`glass-link ${className}`} {...props}>
    {map && <svg width="0" height="0" aria-hidden="true">
      <filter id={id} x="0" y="0" width={width} height={height} filterUnits="userSpaceOnUse" colorInterpolationFilters="sRGB">
        <feImage href={map} x="0" y="0" width={width} height={height} preserveAspectRatio="none" result="lens" />
        <feDisplacementMap in="SourceGraphic" in2="lens" scale={BEND * 2} xChannelSelector="R" yChannelSelector="G" />
      </filter>
    </svg>}
    <span className="glass-body" style={map ? { backdropFilter: `blur(7px) saturate(1.25) url(#${id})` } : undefined} aria-hidden="true" />
    <span className="glass-label">{children}</span>
  </a>;
}
