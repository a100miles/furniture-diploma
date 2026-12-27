import { useState } from "react";
import { useI18n } from "../i18n";
import { Icon } from "./Icon";
import "./cookiePrompt.css";

const KEY = "aula.cookies";
const answered = () => { try { return Boolean(localStorage.getItem(KEY)); } catch { return false; } };

/** A placeholder: it asks once and remembers the answer in this browser. The site sets no cookies, and nothing reads the
 * answer yet. Whatever sets cookies one day has to look at it first. Only the main page asks: in the studio the card
 * would lie over the search. */
export function CookiePrompt() {
  const { t } = useI18n();
  const [open, setOpen] = useState(() => !answered());
  if (!open) return null;
  const answer = (value: "yes" | "no") => {
    try { localStorage.setItem(KEY, value); } catch { /* A private window: it asks again next time. */ }
    setOpen(false);
  };
  return <aside className="cookies" aria-labelledby="cookies-heading">
    <h2 id="cookies-heading"><Icon name="cookie" size={25} />{t("May we use cookies?")}</h2>
    <p>{t("They would show us how aula is used. Your projects stay in this browser either way.")}</p>
    <button type="button" onClick={() => answer("no")}>{t("Decline")}</button>
    <button type="button" onClick={() => answer("yes")}>{t("Accept")}</button>
  </aside>;
}
