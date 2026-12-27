import { useCallback, useEffect, useMemo, useRef, useState, type CSSProperties, type FocusEvent, type MouseEventHandler, type PointerEvent } from "react";
import { kzt } from "../../src/lib/format";
import { useI18n } from "../i18n";
import { GlassLink } from "../ui/GlassLink";
import { Icon } from "../ui/Icon";
import { useTheme } from "../ui/theme";
import { createScene, pencilled, pieces, type Piece, type Scene } from "../ui/roomScene";
import "./possibilities.css";

/** Real items like the ones in the picture, with their sizes in centimetres. From pipeline/data/mebel_kz.json,
 * collected on 23 October 2026. flag: where the price tag points at in the picture. */
const items: Partial<Record<Piece, { name: string; width: number; depth: number; price: number; flag: [number, number] }>> = {
  sofa: { name: "Numo", width: 216, depth: 90, price: 321480, flag: [1240, 1110] },
  table: { name: "Jonas", width: 82, depth: 82, price: 176020, flag: [1905, 1205] },
  shelf: { name: "Torvall", width: 80, depth: 40, price: 160700, flag: [1750, 632] },
  side: { name: "Digars", width: 163, depth: 40, price: 214300, flag: [2010, 1030] },
  chair: { name: "Tilar", width: 75, depth: 80, price: 214300, flag: [2640, 1066] },
};

type Word = { text: string; after: string; key?: Piece | "size"; at: number };
/** Words of the story; [sofa:grey sofa] is a phrase that brings the sofa into the room. */
const read = (story: string) => [...story.matchAll(/\[(\w+):([^\]]+)\](\S*)|\S+/g)]
  .map(([whole, key, text, after], at): Word => key ? { text, after, key: key as Word["key"], at } : { text: whole, after: "", at });
/** Every sentence starts on a new line. */
const sentences = (story: Word[]) => story.reduce<Word[][]>((all, word, i) => {
  if (!i || /\.$/.test(story[i - 1].text + story[i - 1].after)) all.push([]);
  all[all.length - 1].push(word);
  return all;
}, []);

const between = (value: number, from: number, to: number) => Math.min(1, Math.max(0, (value - from) / (to - from)));
const ease = (x: number) => x * x * (3 - 2 * x);

/** A number that counts its way to a new value. */
function useCount(goal: number, still: boolean) {
  const [shown, setShown] = useState(goal);
  const now = useRef(goal);
  useEffect(() => {
    const from = now.current, began = performance.now();
    let frame = 0;
    const step = (time: number) => {
      const part = still ? 1 : 1 - (1 - between(time - began, 0, 700)) ** 3;
      setShown(now.current = Math.round(from + (goal - from) * part));
      if (part < 1) frame = requestAnimationFrame(step);
    };
    frame = requestAnimationFrame(step);
    return () => cancelAnimationFrame(frame);
  }, [goal, still]);
  return shown;
}

/** The second part of the main page: a sentence that furnishes a room. It is told by scrolling, and its
 * words and the furniture itself can be clicked at any time. */
export function Possibilities({ start }: { start: MouseEventHandler<HTMLAnchorElement> }) {
  const { t, tn } = useI18n();
  const story = useMemo(() => read(t("My living room is [size:5.2 by 4.1 metres]. I need a [sofa:grey sofa], a [table:wooden coffee table], a [shelf:bookshelf] for the corner, a [side:TV stand] and an [chair:armchair] by the window. [home:Make it feel like home.]")), [t]);
  const [still] = useState(() => matchMedia("(prefers-reduced-motion: reduce)").matches);
  const section = useRef<HTMLElement>(null), stage = useRef<HTMLDivElement>(null), canvas = useRef<HTMLCanvasElement>(null);
  const [scene, setScene] = useState<Scene>();
  const dark = useTheme() === "dark";
  useEffect(() => scene?.night(dark), [scene, dark]);
  const [told, setTold] = useState(still ? story.length : 0);
  const [choice, setChoice] = useState<Partial<Record<Piece | "size", boolean>>>({});
  const [pointed, setPointed] = useState<Piece | "size">();
  const [arrived, setArrived] = useState<Piece>();
  const isOn = (key: Piece | "size") => choice[key] ?? story.findIndex(word => word.key === key) < told;
  const inRoom = pieces.filter(isOn), shown = inRoom.join();
  const bought = inRoom.flatMap(piece => items[piece] ?? []);
  const total = useCount(bought.reduce((sum, item) => sum + item.price, 0), still);

  // The page is laid out in the picture's own measure, so that words and marks keep their place on it.
  const place = useCallback((view: Scene["view"]) => {
    if (!stage.current) return;
    for (const [name, value] of [["--vx", view.x], ["--vy", view.y], ["--vs", view.scale], ["--painted", view.painted]] as const) stage.current.style.setProperty(name, value.toFixed(4));
    stage.current.dataset.painted = String(view.painted > .1);
  }, []);

  useEffect(() => {
    if (!canvas.current) return;
    const made = createScene(canvas.current, still, place);
    const watch = new ResizeObserver(made.resize);
    watch.observe(canvas.current);
    made.resize();
    setScene(made);
    // The first screen comes first. To draw the room the page has to wait for the graphics card, and would stand still
    // while that is busy with the first screen. So the room comes once the page has run smoothly for a moment, or when
    // the visitor gets near. Without it the pencil drawing stays.
    let frame = 0, last = 0, since = 0;
    const load = () => {
      if (!frame) return;
      cancelAnimationFrame(frame);
      frame = 0;
      near.disconnect();
      made.load().catch(() => {});
    };
    const settle = (now: number) => {
      if (now - last > 50) since = now;
      last = now;
      if (now - since > 300) load();
      else frame = requestAnimationFrame(settle);
    };
    const near = new IntersectionObserver(seen => { if (seen.some(entry => entry.isIntersecting)) load(); }, { rootMargin: "0px 0px 25%" });
    frame = requestAnimationFrame(settle);
    near.observe(canvas.current);
    return () => { cancelAnimationFrame(frame); near.disconnect(); watch.disconnect(); made.end(); };
  }, [still, place]);

  // Scrolling draws the room on the sheet while it comes in, and paints it once it fills the screen. Then it tells the
  // story word by word.
  useEffect(() => {
    if (still) return;
    // The same screens as in possibilities.css: there the story stands above the room, and need not wait for its paint.
    const narrow = matchMedia("(max-aspect-ratio: 142/100)");
    const follow = () => {
      if (!section.current) return;
      // Screens scrolled since the sheet came in at the bottom. From 1 to 4.8 it stays in place.
      const gone = 1 - section.current.getBoundingClientRect().top / innerHeight;
      // On wide screens the story hangs on the wall once that is painted.
      const told = narrow.matches ? 1.3 : 1.86;
      stage.current?.style.setProperty("--sketch", between(gone, 0, .98).toFixed(4));
      stage.current?.style.setProperty("--told", between(gone, told, told + .18).toFixed(4));
      stage.current!.dataset.told = String(gone > told);
      scene?.empty(between(gone, .3, 1.06), between(gone, .98, 1.96));
      setTold(Math.round(between(gone, 2.14, 4.41) * story.length));
    };
    follow();
    addEventListener("scroll", follow, { passive: true });
    addEventListener("resize", follow);
    return () => { removeEventListener("scroll", follow); removeEventListener("resize", follow); };
  }, [still, story, scene]);

  /** The keyboard can reach the words before they are on the page. Then the page goes to where the story begins. */
  const reach = (event: FocusEvent) => {
    const ahead = section.current!.getBoundingClientRect().top + 1.04 * innerHeight;
    if (!still && ahead > 0 && event.target.matches(":focus-visible")) scrollBy({ top: ahead, behavior: "instant" });
  };

  const before = useRef<string[]>([]);
  useEffect(() => {
    const now = shown ? shown.split(",") as Piece[] : [];
    for (const piece of pieces) {
      const on = now.includes(piece);
      scene?.show(piece, on);
      if (on && !before.current.includes(piece)) {
        scene?.lookAt(piece);
        setArrived(piece);
      }
    }
    before.current = now;
  }, [shown, scene]);
  // Whatever comes into the room shows its price for a moment. It lasts as long as flag-visit in the styles.
  useEffect(() => {
    if (!arrived) return;
    const timer = setTimeout(() => setArrived(undefined), 3400);
    return () => clearTimeout(timer);
  }, [arrived]);
  useEffect(() => {
    for (const piece of pieces) {
      const on = isOn(piece);
      scene?.glow(piece, on && pointed === piece);
      scene?.sketch(piece, on || pointed === piece);
    }
  }, [pointed, shown, scene]);

  const toggle = (key: Piece | "size") => setChoice(old => ({ ...old, [key]: !isOn(key) }));

  // On a narrow screen the room is wider than the canvas, and a finger turns it.
  const drag = useRef<{ x: number; moved: boolean }>();
  const point = (event: PointerEvent<HTMLCanvasElement>) => {
    const box = event.currentTarget.getBoundingClientRect();
    if (drag.current && scene?.view.close) {
      const by = event.clientX - drag.current.x;
      if (Math.abs(by) > 4) drag.current.moved = true;
      if (drag.current.moved) { scene.turn(by); drag.current.x = event.clientX; }
    }
    if (event.pointerType === "mouse") setPointed(scene?.at(event.clientX - box.left, event.clientY - box.top));
  };
  const tagged = pointed && pointed !== "size" ? pointed : arrived, item = tagged && isOn(tagged) ? items[tagged] : undefined;

  return <section className="possibilities" ref={section} aria-labelledby="possibilities-heading">
    <div className="room-stage" ref={stage} data-told={still} onPointerLeave={() => scene?.look(0, 0)}
      onPointerMove={event => { if (event.pointerType === "mouse") scene?.look(event.clientX / innerWidth * 2 - 1, event.clientY / innerHeight * 2 - 1); }} style={{ "--sketch": +still, "--told": +still, "--painted": 0 } as CSSProperties}>
      <div className="room">
        <canvas ref={canvas} role="img" aria-label={t("A living room that fills with the furniture you choose")} data-pointing={Boolean(pointed)}
          onPointerDown={event => { drag.current = { x: event.clientX, moved: false }; }}
          onPointerMove={point}
          onPointerLeave={() => { drag.current = undefined; setPointed(undefined); }}
          onClick={event => {
            const box = event.currentTarget.getBoundingClientRect(), dragged = drag.current?.moved;
            drag.current = undefined;
            const piece = dragged ? undefined : scene?.at(event.clientX - box.left, event.clientY - box.top);
            if (piece) toggle(piece);
          }} />
        <div className="marks" aria-hidden="true">
          <svg className="on-room pencilled" viewBox="0 0 3104 1728">
            {pencilled.map((line, i) => <path key={line} pathLength="1" d={line} style={{ "--at": i / pencilled.length } as CSSProperties} />)}
          </svg>
          <svg className="on-room measures" viewBox="0 0 3104 1728" data-shown={isOn("size") && (!inRoom.length || pointed === "size")}>
            <path pathLength="1" d="M1470 1236q620 24 1262 52M1477 1222l-13 28M2740 1273l-14 30" />
            <path pathLength="1" d="M1556 1226Q1210 1394 930 1522M1546 1212l20 29M920 1503l20 36" />
            <text transform="translate(2090 1318) rotate(2.3)">{t("4.1 m")}</text>
            <text transform="translate(1270 1420) rotate(-24.5)">{t("5.2 m")}</text>
          </svg>
        </div>
        {item && <p className="flag" key={item.name} data-visiting={tagged !== pointed} style={{ "--at-x": item.flag[0], "--at-y": item.flag[1] } as CSSProperties}>
          <em>{item.name}</em> {t("{width} × {depth} cm", { width: item.width, depth: item.depth })} <b>{kzt(item.price)}</b>
        </p>}
      </div>
      <div className="telling" onFocus={reach}>
        <h2 id="possibilities-heading">{t("Say what you need, and see it in your room")}</h2>
        <p className="story framed">{sentences(story).map(words => <span className="sentence" key={words[0].at}>{words.map(({ text, after, key, at }, i) => {
          const lit = at < told || Boolean(key && isOn(key));
          // A short word stays on the line of the word it belongs to.
          return [i > 0 && (words[i - 1].text.length < 3 ? "\u00a0" : " "), <span key={at} data-lit={lit}>{key
            ? <button type="button" data-piece={key} aria-pressed={isOn(key)} onClick={() => toggle(key)}
              onPointerEnter={event => { if (event.pointerType === "mouse") setPointed(key); }} onPointerLeave={() => setPointed(undefined)}
              onFocus={event => { if (event.currentTarget.matches(":focus-visible")) setPointed(key); }} onBlur={() => setPointed(undefined)}>{text}</button>
            : text}{after}</span>];
        })} </span>)}</p>
        <p className="sum framed" data-shown={bought.length > 0}>
          <b>{kzt(total)}</b>{" "}
          <span>{tn(bought.length, "{n} piece like this at Mebel.kz, price of 23 October 2026", "{n} pieces like these at Mebel.kz, prices of 23 October 2026")}</span>
        </p>
        <GlassLink className="own-room" href="/planner" onClick={start} data-shown={told >= story.length}>{t("Plan your own room")}<Icon name="arrow" /></GlassLink>
      </div>
    </div>
  </section>;
}
