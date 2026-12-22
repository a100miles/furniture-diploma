import { useEffect, useRef, type ReactNode } from "react";
import { useI18n } from "../i18n";
import { IconButton } from "./Icon";

export function Drawer({ title, close, children }: { title: string; close: () => void; children: ReactNode }) {
  const { t } = useI18n();
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = ref.current!;
    dialog.showModal();
    return () => dialog.close();
  }, []);

  return (
    <dialog ref={ref} aria-label={title} onCancel={close}
      onClick={event => { if (event.target === event.currentTarget) close(); }}>
      <div className="drawer">
        <div className="drawer-title">
          <h2>{title}</h2>
          <IconButton icon="close" label={t("Close panel")} onClick={close} />
        </div>
        {children}
      </div>
    </dialog>
  );
}
