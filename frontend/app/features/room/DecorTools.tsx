import { useState } from "react";
import { decorKinds, decorSize, type DecorKind } from "../../services/decor";
import type { Editor } from "../../state/useProject";
import { IconButton } from "../../ui/Icon";
import { useI18n } from "../../i18n";
import type { DecorIndex } from "./generic";

const groups: { label: string; kinds: DecorKind[] }[] = [
  { label: "Lamps", kinds: ["floor_lamp", "table_lamp", "pendant"] },
  { label: "Rugs", kinds: ["rug"] },
  { label: "Pictures and mirrors", kinds: ["picture", "mirror"] },
  { label: "Plants and vases", kinds: ["plant", "vase"] },
  { label: "Dining and seats", kinds: ["dining_table", "dining_chair", "ottoman"] },
];

/** Samples to put into the room. They are not products, and the tray says so. */
export function DecorTools({ editor, decor, close }: { editor: Editor; decor: DecorIndex; close: () => void }) {
  const { t } = useI18n();
  const [open, setOpen] = useState(0);
  return <div className="decor-tools glass" role="group" aria-label={t("Decor")}>
    <div className="decor-groups">
      {groups.map(({ label }, i) => <button key={label} aria-pressed={i === open} onClick={() => setOpen(i)}>{t(label)}</button>)}
      <IconButton icon="check" label={t("Finish adding decor")} onClick={close} />
    </div>
    <div className="decor-models">
      {groups[open].kinds.flatMap(kind => (decor[kind] ?? []).map(model => {
        const size = decorSize(kind, model.size), [w, h, d] = size.map(v => Math.round(v * 100));
        return <button key={model.id} title={`${t(decorKinds[kind].label)} · ${t("{w} × {d} × {h} cm", { w, d, h })}`}
          aria-label={t("Add: {name}", { name: t(decorKinds[kind].label).toLowerCase() })} onClick={() => editor.addDecor(kind, { id: model.id, size })}>
          <img src={`${import.meta.env.BASE_URL}models/thumbs/${model.id}.webp`} width={54} height={54} alt="" draggable={false} />
        </button>;
      }))}
    </div>
    <p>{t("Samples from Amazon Berkeley Objects. No store here sells them, so they have no price.")}</p>
  </div>;
}
