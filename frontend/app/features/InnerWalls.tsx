import { useState } from "react";
import { turnedWall, WALL_LIMITS, type InnerWall } from "../services/walls";
import type { Editor } from "../state/useProject";
import type { Walls } from "../state/useWalls";
import { Icon, IconButton } from "../ui/Icon";
import { useI18n } from "../i18n";
import { Metres } from "./Openings";

/** Interior walls in numbers: where each one stands, where it starts and ends, and its doors. */
export function InnerWalls({ editor, walls }: { editor: Editor; walls: Walls }) {
  const { t } = useI18n();
  const { room } = editor.project;
  const list = room.walls ?? [];
  const [error, setError] = useState("");
  function change(wall: InnerWall, changes: Partial<InnerWall>) {
    setError(t(editor.setWalls(list.map(w => w === wall ? { ...w, ...changes } : w))));
  }
  return (
    <section className="openings-editor">
      <h2>{t("Interior walls")}</h2>
      {list.length === 0 && <p className="hint">{t("No interior walls yet.")}</p>}
      <ul>
        {list.map((wall, i) => {
          const name = t("Interior wall {n}", { n: i + 1 });
          return <li key={wall.id} aria-label={name}>
            <div className="opening-head inner">
              <strong>{name}</strong>
              <IconButton icon="rotate" label={t("Turn {name} by 90°", { name: name.toLowerCase() })} onClick={() => change(wall, turnedWall(room, wall))} />
              <IconButton icon="remove" label={t("Remove {name}", { name: name.toLowerCase() })}
                onClick={() => setError(t(editor.setWalls(list.filter(w => w !== wall))))} />
            </div>
            <div className="opening-size thirds">
              <Metres name={wall.along === "x" ? t("From back") : t("From left")} owner={name} value={wall.at} commit={at => change(wall, { at })} />
              <Metres name={t("Start")} owner={name} value={wall.from} commit={from => change(wall, { from })} />
              <Metres name={t("End")} owner={name} value={wall.to} commit={to => change(wall, { to })} />
            </div>
            {wall.doors.map((door, j) => {
              const label = `${name}, ${t("Door {n}", { n: j + 1 }).toLowerCase()}`;
              const doors = (next: Partial<typeof door>) => change(wall, { doors: wall.doors.map(d => d === door ? { ...d, ...next } : d) });
              return <div className="opening-size inner-door" key={j}>
                <Metres name={t("Door centre")} owner={label} value={door.offset} commit={offset => doors({ offset })} />
                <Metres name={t("Width")} owner={label} value={door.width} commit={width => doors({ width })} />
                <IconButton icon="remove" label={t("Remove {name}", { name: label.toLowerCase() })}
                  onClick={() => change(wall, { doors: wall.doors.filter(d => d !== door) })} />
              </div>;
            })}
            {wall.doors.length < WALL_LIMITS.doors && <button className="add-door" onClick={() => walls.addDoor(wall)}>
              <Icon name="plus" size={16} /> {t("Door")}</button>}
          </li>;
        })}
      </ul>
      {error && <p className="dimension-error" role="alert">{error}</p>}
      <div className="opening-actions">
        <button onClick={walls.add} disabled={list.length >= WALL_LIMITS.count}><Icon name="plus" size={17} /> {t("Wall")}</button>
        <button onClick={() => walls.toggle()} aria-pressed={walls.editing}><Icon name="walls" size={17} /> {walls.editing ? t("Done") : t("Edit in view")}</button>
      </div>
      <details className="hint"><summary>{t("How to measure")}</summary><p>{t("Distances run from the left or the back wall. A wall’s place is measured to its middle. It is 10 cm thick, like a plasterboard partition.")}</p></details>
    </section>
  );
}
