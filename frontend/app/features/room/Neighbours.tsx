import { Html } from "@react-three/drei/web/Html";
import { memo } from "react";
import type { Style } from "../../../src/lib/types";
import { cm, focusable, type ApartmentState } from "../../services/apartment";
import type { Editor } from "../../state/useProject";
import { useI18n } from "../../i18n";
import { Furniture } from "./Furniture";
import type { GenericIndex } from "./generic";

/** The other rooms of the apartment: their furniture, and labels that open them. */
export const Neighbours = memo(function Neighbours({ apartment, products, style, models, onFail, labels, open }: {
  apartment: ApartmentState; products: Editor["products"]; style: Style | ""; models: GenericIndex;
  onFail: (asset: string) => void; labels: boolean; open: (id: string) => void;
}) {
  const { t } = useI18n();
  const { plan, focus, visited } = apartment;
  const target = plan.rooms.find(r => r.id === focus)!;
  return <group position={[-target.x, 0, -target.z]}>
    {plan.rooms.filter(r => r.id !== focus).map(room => <group key={room.id}>
      {(visited[room.id]?.items ?? []).map(item => <group key={item.uid} position={[room.x + item.x, 0, room.z + item.z]}
        rotation-y={-item.rotation * Math.PI / 180}>
        <Furniture product={products[item.item_id]} models={models} style={style} onFail={onFail} />
      </group>)}
      {labels && <Html position={[room.x + room.width / 2, .05, room.z + room.length / 2]} center zIndexRange={[5, 0]}>
        <button className="flat-label" disabled={!focusable(room)}
          title={focusable(room) ? t("Furnish: {room}", { room: t(room.name).toLowerCase() }) : t("Too small to furnish")}
          onClick={() => open(room.id)}>
          {t(room.name)}<small>{t("{w} × {l} m", { w: cm(room.width), l: cm(room.length) })}</small>
        </button>
      </Html>}
    </group>)}
  </group>;
});
