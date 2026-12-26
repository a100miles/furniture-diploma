import { useEffect, useRef, type ReactNode } from "react";
import { useI18n } from "../i18n";
import { IconButton } from "./Icon";

export function Drawer({ title, close, children }: { title: string; close: () => void; children: ReactNode }) {
  const { t } = useI18n();
  const ref = useRef<HTMLDialogElement>(null);
  const origin = useRef<number>();
  function release() {
    origin.current = undefined;
    ref.current?.style.removeProperty("translate");
  }
  useEffect(() => {
    const dialog = ref.current!;
    dialog.showModal();
    return () => dialog.close();
  }, []);

  return (
    <dialog ref={ref} aria-label={title} onCancel={close}
      onClick={event => { if (event.target === event.currentTarget) close(); }}>
      <div className="drawer">
        <div className="drawer-title"
          onPointerDown={e => {
            if (e.pointerType !== "touch" || (e.target as Element).closest("button") || !matchMedia("(max-width: 640px)").matches) return;
            e.currentTarget.setPointerCapture(e.pointerId);
            origin.current = e.clientY;
          }}
          onPointerMove={e => {
            if (origin.current !== undefined && e.currentTarget.hasPointerCapture(e.pointerId)) {
              ref.current!.style.translate = "0 " + Math.max(0, e.clientY - origin.current) + "px";
            }
          }}
          onPointerUp={e => {
            if (origin.current !== undefined && e.clientY - origin.current > 72) close();
            release();
          }}
          onLostPointerCapture={release}>
          <h2>{title}</h2>
          <IconButton icon="close" label={t("Close panel")} onClick={close} />
        </div>
        {children}
      </div>
    </dialog>
  );
}
