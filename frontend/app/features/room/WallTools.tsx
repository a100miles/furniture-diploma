import type { Wall } from "../../../src/lib/types";
import { WALLS } from "../../services/openings";
import { WALL_LIMITS } from "../../services/walls";
import { isOuter, type Walls } from "../../state/useWalls";
import type { Editor } from "../../state/useProject";
import { Icon, IconButton } from "../../ui/Icon";
import { useI18n } from "../../i18n";

/** Takes the place of the furniture tools while walls are edited. */
export function WallTools({ editor, walls }: { editor: Editor; walls: Walls }) {
  const { t } = useI18n();
  const { selected, inner } = walls;
  const list = editor.project.room.walls ?? [];
  const names: Record<Wall, string> = { back: t("Back wall"), left: t("Left wall"), front: t("Front wall"), right: t("Right wall") };
  const outer = isOuter(selected) ? walls.state(selected) : "up";
  const notes = { up: "", down: ` (${t("taken down")})`, open: ` (${t("open on the plan")})` };
  return <div className="selection wall-tools glass">
    <select aria-label={t("Select a wall")} value={selected ?? ""} onChange={event => walls.select(event.target.value || null)}>
      <option value="">{t("Select a wall")}</option>
      {WALLS.map(wall => <option key={wall} value={wall}>{names[wall]}{notes[walls.state(wall)]}</option>)}
      {list.map((wall, i) => <option key={wall.id} value={wall.id}>{t("Interior wall {n}", { n: i + 1 })}</option>)}
    </select>
    <button className="tool-label" onClick={walls.add} disabled={list.length >= WALL_LIMITS.count}
      aria-label={t("Add an interior wall")} title={t("Add an interior wall")}>
      <Icon name="plus" size={18} /><span>{t("Wall")}</span>
    </button>
    {inner && <>
      <IconButton icon="door" label={t("Add a door to this wall")} onClick={() => walls.addDoor()} />
      <IconButton icon="rotate" label={t("Turn the wall by 90° (R)")} onClick={walls.turn} />
    </>}
    {selected && outer !== "open" && (outer === "down" ? <IconButton icon="undo" label={t("Put this wall back up")} onClick={walls.remove} />
      : <IconButton icon="remove" label={inner ? t("Remove this wall (Delete)") : t("Take this wall down (Delete)")} onClick={walls.remove} />)}
    <IconButton icon="check" label={t("Finish editing walls")} onClick={() => walls.toggle(false)} />
  </div>;
}
