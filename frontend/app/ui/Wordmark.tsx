import { useI18n } from "../i18n";

export function Wordmark() {
  const { t } = useI18n();
  return (
    <a className="wordmark" href="/" aria-label={t("aula home")}>
      <img src="/aula.svg" width="440" height="440" alt="" />
    </a>
  );
}
