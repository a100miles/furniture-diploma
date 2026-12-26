import { useI18n } from "../i18n";

/** Plain EN / RU text button: one click switches to the other language. */
export function LanguageSwitch() {
  const { lang, setLang, t } = useI18n();
  const next = lang === "ru" ? "en" : "ru";
  return (
    <button type="button" className="language-switch" onClick={() => setLang(next)}
      aria-label={`${t("Language")}: ${lang === "ru" ? "Русский" : "English"}`}>
      {lang.toUpperCase()}
    </button>
  );
}
