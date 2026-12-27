import { useLayoutEffect, useRef, type PointerEvent } from "react";
import "./scrollSlider.css";

/** Does this browser give scrollbars a strip of their own? On phones and Macs they lie over the page already. */
function takesSpace() {
  const probe = document.createElement("div");
  probe.style.cssText = "position: absolute; visibility: hidden; width: 60px; height: 60px; overflow: scroll; scrollbar-width: auto";
  document.body.append(probe);
  const wide = probe.offsetWidth > probe.clientWidth;
  probe.remove();
  return wide;
}

/** The scrollbar of the page: a slider that lies over it, without arrows and without a strip beside the picture.
 * Wheel, keys and touch scroll as always, so for them and for screen readers nothing changes. */
export function ScrollSlider() {
  const slider = useRef<HTMLDivElement>(null);
  /** Where the slider was taken: the pointer, and how far the page was scrolled. */
  const held = useRef<{ y: number; top: number }>();
  const page = document.documentElement;
  // Short on purpose, and the same on every page.
  const long = () => 60;

  useLayoutEffect(() => {
    // With forced colours the visitor's own scrollbar is easier to see.
    if (!takesSpace() || matchMedia("(forced-colors: active)").matches) return;
    const place = () => {
      const { scrollHeight, scrollTop } = page, more = scrollHeight - innerHeight;
      if (!slider.current) return;
      slider.current.hidden = more < 2;
      slider.current.style.height = `${long()}px`;
      slider.current.style.translate = `0 ${(innerHeight - long()) * Math.min(1, Math.max(0, scrollTop / more)) || 0}px`;
    };
    page.dataset.slider = "";
    const watch = new ResizeObserver(place);
    watch.observe(document.body);
    addEventListener("scroll", place, { passive: true });
    addEventListener("resize", place);
    place();
    return () => {
      delete page.dataset.slider;
      watch.disconnect();
      removeEventListener("scroll", place);
      removeEventListener("resize", place);
    };
  }, []);

  const drag = (event: PointerEvent) => {
    if (!held.current) return;
    const share = (page.scrollHeight - innerHeight) / (innerHeight - long());
    page.scrollTo({ top: held.current.top + (event.clientY - held.current.y) * share, behavior: "instant" });
  };
  return <div className="scroll-slider" ref={slider} hidden aria-hidden="true"
    onPointerDown={event => {
      if (event.button) return;
      event.currentTarget.setPointerCapture(event.pointerId);
      held.current = { y: event.clientY, top: page.scrollTop };
    }}
    onPointerMove={drag}
    onLostPointerCapture={() => { held.current = undefined; }} />;
}
