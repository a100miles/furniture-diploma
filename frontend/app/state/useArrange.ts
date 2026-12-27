import { useLayoutEffect, useRef, useState } from "react";
import { tr } from "../i18n";
import { ARRANGE_LIMIT, arrangeRoom, ServiceError } from "../services/ai";
import type { Editor } from "./useProject";

/** A pending result belongs to one exact room, product list and set of placements. */
export function useArrange(editor: Editor) {
  const [busy, setBusy] = useState(false);
  const request = useRef<AbortController | null>(null);
  // Without a request there is nothing to reset: an update after every step of a drag would add up
  // to more nested updates than React allows.
  const stop = () => {
    if (!request.current) return;
    request.current.abort();
    request.current = null;
    setBusy(false);
  };
  useLayoutEffect(() => stop, [editor.project]);
  async function arrange(instructions = "") {
    const { items } = editor.project;
    if (items.length > ARRANGE_LIMIT) return editor.say(tr("Automatic arrangement handles up to {n} pieces.", { n: ARRANGE_LIMIT }));
    request.current?.abort();
    const controller = request.current = new AbortController();
    setBusy(true);
    try {
      const { placements, unplaced, note } = await arrangeRoom(editor.project, editor.products, controller.signal, instructions);
      if (!controller.signal.aborted) editor.applyArrangement(placements, unplaced, note);
    } catch (error) {
      if (!controller.signal.aborted) {
        editor.say(error instanceof ServiceError ? error.message : tr("The AI service can’t be reached. Try again."));
      }
    } finally {
      if (request.current === controller) {
        request.current = null;
        setBusy(false);
      }
    }
  }
  return { busy, arrange, cancel: stop };
}
