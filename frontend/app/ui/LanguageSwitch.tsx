import { LANGS, useI18n } from "../i18n";

/** EN / RU switch. Each button names its language in that language for screen readers. */
export function LanguageSwitch() {
  const { lang, setLang, t } = useI18n();
  return (
    <div className="language-switch" role="group" aria-label={t("Language")}>
      {LANGS.map(l => <button key={l.id} lang={l.id} aria-label={l.name} aria-pressed={lang === l.id}
        onClick={() => setLang(l.id)}>{l.label}</button>)}
    </div>
  );
}
