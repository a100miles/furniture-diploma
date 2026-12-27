import { useState } from "react";
import { FLOORS, floorOf, floors, type Floor } from "../../services/floors";
import type { Editor } from "../../state/useProject";
import { IconButton } from "../../ui/Icon";
import { useI18n } from "../../i18n";

const groups = [...new Set(FLOORS.map(id => floors[id].group))];

/** Samples of every floor. Pointing at one shows it in the room, choosing it keeps it. */
export function FloorTools({ editor, preview, close }: { editor: Editor; preview: (floor: Floor | null) => void; close: () => void }) {
  const { t } = useI18n();
  const { room, apartment } = editor.project;
  const chosen = floorOf(room, apartment?.plan.rooms.find(r => r.id === apartment.focus)?.name);
  const [near, setNear] = useState<Floor | null>(null);
  function look(floor: Floor | null) {
    setNear(floor);
    preview(floor);
  }
  const shown = near ?? chosen;
  return <div className="floor-tools glass" role="radiogroup" aria-label={t("Floor")} onPointerLeave={() => look(null)}>
    {groups.map(group => <div key={group} className="floor-group">
      <p aria-hidden="true">{t(group)}{floors[shown].group === group && <b> · {t(floors[shown].label)}</b>}</p>
      <div>
        {FLOORS.filter(id => floors[id].group === group).map(id => <label key={id} title={t(floors[id].label)}
          onPointerEnter={event => { if (event.pointerType === "mouse") look(id); }}>
          <input type="radio" name="floor" checked={id === chosen} aria-label={t(floors[id].label)}
            onChange={() => { look(null); editor.setFloor(id); }} />
          <img src={`${import.meta.env.BASE_URL}textures/swatches/${id}.webp`} width={38} height={38} alt="" draggable={false} />
        </label>)}
      </div>
    </div>)}
    <IconButton icon="check" label={t("Finish choosing a floor")} onClick={close} />
  </div>;
}
