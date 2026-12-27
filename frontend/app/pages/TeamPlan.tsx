import { useEffect, useRef, useState, type CSSProperties } from "react";
import { useI18n } from "../i18n";
import { GitHubLink } from "../ui/GitHubLink";
import { IconButton } from "../ui/Icon";
import { Wash } from "../ui/Wash";
import "./teamPlan.css";

/** Furniture seen from above, in centimetres around its own middle. Whatever has a back has it at the top. */
const symbols = {
  desk: "M-70-34Q0-37 71-35L70 35Q0 36-71 34ZM-22-20 23-21 24 6-23 7ZM-29 14 30 13",
  chair: "M-22-16Q0-21 22-17L24 20Q0 25-23 21ZM-26-20Q0-33 27-21",
  shelf: "M-80-17Q0-19 80-17L79 17Q0 18-80 16ZM-41-17-40 16M1-18 0 17M41-17 40 17M-74-9-46-10M-34-9-6-10M8-10 34-9M47-9 73-10",
  plant: "M0 0Q-13-14-5-31Q11-16 0 0ZM0 0Q13-15 30-9Q17 7 0 0ZM0 0Q17 7 16 27Q-3 20 0 0ZM0 0Q-7 18-25 18Q-22 1 0 0ZM0 0Q-19 0-29-14Q-12-19 0 0Z",
  rug: "M-115-75Q0-78 115-74L114 75Q0 77-115 74ZM-104-64Q0-66 104-64L103 64Q0 66-104 64Z",
  sofa: "M-105-41Q-105-46-98-46Q0-48 99-46Q105-46 105-40L104 40Q104 45 98 45Q0 46-98 45Q-104 45-104 40ZM-84 44-85-23Q0-26 85-24L84 44M0-25 1 45",
  armchair: "M-41-35Q-41-40-35-40Q0-42 36-40Q41-40 41-34L40 35Q40 40 34 40Q0 41-35 40Q-40 40-40 34ZM-25 39-26-20Q0-23 26-21L25 39",
  table: "M42 0C42 56-42 55-42 0S42-56 42 0Z",
  lamp: "M18 0C18 24-18 24-18 0S18-24 18 0ZM-8-8 8 8M8-8-8 8",
  rack: "M-60-22Q0-24 60-22L59 22Q0 23-60 22ZM-60 0 60 0M-31-23-31 22M0-23-1 22M30-23 30 22",
  parcel: "M-21-20Q0-22 21-21L20 21Q0 22-21 20ZM-4-21-5 21M4-22 4 21",
} as const;
type Place = readonly [x: number, y: number, turn: number];
/** Where a thing stands: as it was delivered, and in two arrangements. */
type Thing = readonly [keyof typeof symbols, Place, Place, Place];

const study: Thing[] = [
  ["rug", [205, 160, 31], [215, 140, 90], [235, 120, 0]],
  ["shelf", [150, 58, 11], [205, 281, 0], [20, 112, -90]],
  ["desk", [228, 150, -17], [39, 112, -90], [150, 262, 180]],
  ["chair", [105, 215, 40], [100, 112, 90], [150, 203, 0]],
  ["plant", [342, 246, 20], [36, 262, 0], [366, 34, 60]],
];
const store: Thing[] = [
  ["rack", [226, 52, -13], [212, 106, 180], [376, 65, 90]],
  ["rack", [336, 58, 19], [336, 106, 180], [246, 106, 180]],
  ["parcel", [150, 96, 17], [377, 24, 0], [150, 106, 0]],
  ["parcel", [212, 104, -24], [333, 24, 0], [150, 62, 0]],
  ["parcel", [286, 98, 38], [289, 24, 0], [330, 106, 0]],
];
const living: Thing[] = [
  ["rug", [205, 190, 27], [232, 140, 90], [235, 140, 0]],
  ["sofa", [180, 92, -25], [352, 140, 90], [235, 253, 180]],
  ["table", [318, 212, 0], [232, 140, 0], [235, 140, 0]],
  ["armchair", [70, 62, 52], [118, 66, -120], [357, 118, 90]],
  ["lamp", [360, 48, 0], [375, 272, 0], [98, 272, 45]],
  ["plant", [112, 250, 40], [366, 12, 0], [368, 32, 30]],
];

/** A door seen from above. wall: the wall it is in; at: how far along that wall; out: it opens away from the room. */
function Door({ wall, at, out }: { wall: "top" | "right" | "bottom" | "left"; at: string; out?: boolean }) {
  return <span className="plan-door" data-wall={wall} data-out={out} style={{ "--along": at } as CSSProperties} aria-hidden="true">
    <svg viewBox="0 0 100 100"><path pathLength="1" d="M100 100A100 100 0 0 0 0 0" /></svg><i />
  </span>;
}
const Pane = ({ wall, at, long }: { wall: "top" | "right" | "bottom" | "left"; at: string; long: string }) =>
  <span className="plan-window" data-wall={wall} style={{ "--along": at, "--long": long } as CSSProperties} aria-hidden="true" />;

function Room({ area, name, login, role, does, things, size, paint, door, windows }: {
  area: string; name: string; login: string; role: string; does: string; things: Thing[]; size: [number, number];
  paint: readonly [number, number, number]; door: Parameters<typeof Door>[0]; windows: Parameters<typeof Pane>[0][];
}) {
  const { t } = useI18n();
  // 0: nobody has come in yet and everything stands where it was put down; 1 and 2: arranged.
  const [order, setOrder] = useState(0);
  const room = useRef<HTMLElement>(null);
  const enter = () => setOrder(now => now || 1), rearrange = () => setOrder(now => now === 1 ? 2 : 1);
  useEffect(() => {
    // Without a mouse, a room is entered by scrolling to it.
    if (!room.current || matchMedia("(hover: hover)").matches) return;
    const watch = new IntersectionObserver(([entry]) => { if (entry.isIntersecting) enter(); }, { threshold: .6 });
    watch.observe(room.current);
    return () => watch.disconnect();
  }, []);
  const along = parseFloat(door.at) / 100;
  const from = { top: [along, 0], right: [1, along], bottom: [along, 1], left: [0, along] }[door.wall] as [number, number];
  return <article className="room-plan" ref={room} data-open={order > 0} style={{ gridArea: area }} onPointerEnter={event => { if (event.pointerType === "mouse") enter(); }} onFocus={enter}>
    <Wash colour={paint} from={from} on={order > 0} />
    {windows.map(window => <Pane key={window.wall + window.at} {...window} />)}
    <Door {...door} />
    <div className="who">
      <h2>{name}</h2>
      <p className="role">{role}</p>
      <p>{does}</p>
      <div className="links"><GitHubLink name={login} /><IconButton className="again" icon="arrange" label={t("Arrange it differently")} onClick={rearrange} /></div>
    </div>
    <svg className="things" viewBox={`0 0 ${size[0]} ${size[1]}`} aria-hidden="true">
      {things.map(([symbol, ...places], i) => {
        const [x, y, turn] = places[order];
        return <path key={i} d={symbols[symbol]} onClick={rearrange} style={{ transform: `translate(${x}px, ${y}px) rotate(${turn}deg)`, transitionDelay: `${(order ? 350 : 0) + i * 70}ms` }} />;
      })}
    </svg>
  </article>;
}

/** The outline of a box as a hand draws it: never quite straight. */
function unsteady(x: number, y: number, width: number, height: number, seed: number) {
  const shaky = () => ((seed = seed * 16807 % 2147483647) / 2147483647 - .5) * 3.4;
  const corners = [[x, y], [x + width, y], [x + width, y + height], [x, y + height]].map(([a, b]) => [a + shaky() / 2, b + shaky() / 2]);
  return corners.map(([a, b], side) => {
    const [c, d] = corners[(side + 1) % 4], steps = Math.max(2, Math.round(Math.hypot(c - a, d - b) / 75));
    const points = Array.from({ length: steps - 1 }, (_, i) => { const part = (i + 1) / steps; return [a + (c - a) * part + shaky(), b + (d - b) * part + shaky()]; });
    const bends = points.map(([p, q], i) => { const [r, s] = points[i + 1] ?? [c, d], half = points[i + 1] ? 2 : 1; return `Q${p.toFixed(1)} ${q.toFixed(1)} ${((p * (half - 1) + r) / half).toFixed(1)} ${((q * (half - 1) + s) / half).toFixed(1)}`; });
    return `${side ? "" : `M${a.toFixed(1)} ${b.toFixed(1)}`}${bends.join("")}`;
  }).join("") + "Z";
}

const blue = [88, 140, 172] as const, ochre = [214, 156, 66] as const, green = [122, 156, 92] as const;

/** The team as the plan of a flat: a room for each of us, and a hall with the facts. */
export function TeamPlan() {
  const { t } = useI18n();
  // The flat is laid out in one, two or three columns, see teamPlan.css. Doors and windows have to follow.
  const columns = () => innerWidth < 640 ? 0 : innerWidth < 900 ? 1 : 2;
  const [layout, setLayout] = useState(columns);
  useEffect(() => {
    const change = () => setLayout(columns);
    addEventListener("resize", change);
    return () => removeEventListener("resize", change);
  }, []);
  // The walls are one shape of ink: the whole flat with a hole for each room, drawn for the size it has on this screen.
  const flat = useRef<HTMLDivElement>(null);
  const [walls, setWalls] = useState("");
  useEffect(() => {
    if (!flat.current) return;
    const watch = new ResizeObserver(() => {
      const { offsetWidth, offsetHeight } = flat.current!, rooms = flat.current!.querySelectorAll<HTMLElement>(".room-plan, .hall");
      setWalls(unsteady(0, 0, offsetWidth, offsetHeight, 11) + [...rooms].map((room, i) => unsteady(room.offsetLeft, room.offsetTop, room.offsetWidth, room.offsetHeight, 101 + i)).join(""));
    });
    watch.observe(flat.current);
    return () => watch.disconnect();
  }, []);
  return <div className="team-plan" ref={flat}>
    <svg className="walls" aria-hidden="true"><path d={walls} fillRule="evenodd" /></svg>
    <Room area="study" name="Tamerlan Yessimov" login="a100miles" role={t("Team lead, machine learning")} things={study} size={[400, 300]} paint={blue}
      does={t("Teaches aula to read floor plans, understand a request and arrange a room the way a designer would.")}
      door={([{ wall: "top", at: "80%" }, { wall: "right", at: "76%" }, { wall: "right", at: "76%", out: true }] as const)[layout]}
      windows={[{ wall: "left", at: "58%", long: "26%" }, { wall: "top", at: "16%", long: "36%" }]} />
    <Room area="store" name="Sultanbek Zhumagali" login="SULTE4" role={t("Backend and data")} things={store} size={[400, 130]} paint={ochre}
      does={t("Fills the catalogue from real shops and builds the core that keeps furniture inside the walls and off the doors.")}
      door={([{ wall: "top", at: "80%" }, { wall: "right", at: "26%", out: true }, { wall: "bottom", at: "9%" }] as const)[layout]}
      windows={[([{ wall: "right", at: "60%", long: "28%" }, { wall: "bottom", at: "14%", long: "30%" }, { wall: "top", at: "34%", long: "40%" }] as const)[layout]]} />
    <Room area="living" name="Muzaffar Kapezov" login="MuzzOne333" role={t("Frontend and 3D")} things={living} size={[400, 300]} paint={green}
      does={t("Draws the rooms you see in 3D, and asked people how they really choose furniture.")}
      door={([{ wall: "top", at: "80%" }, { wall: "bottom", at: "7%", out: true }, { wall: "left", at: "76%", out: true }] as const)[layout]}
      windows={[{ wall: "right", at: "54%", long: "34%" }, ...([[], [{ wall: "top", at: "30%", long: "40%" }], [{ wall: "bottom", at: "20%", long: "40%" }]] as const)[layout]]} />
    <div className="hall">
      <p><em>{t("Diploma project")}</em></p>
      <p>{t("Astana IT University")}<br />{t("Software Engineering, SE-2420")}<br />2026–2027</p>
      <p>{t("Supervisor: {name}", { name: "Nurzhamal Kashkimbayeva" })}</p>
      {layout > 0 && <Door wall="bottom" at="calc(50% - var(--door) / 2)" out />}
    </div>
  </div>;
}
