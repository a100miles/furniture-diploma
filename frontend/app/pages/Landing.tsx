import { useI18n } from "../i18n";
import { LanguageSwitch } from "../ui/LanguageSwitch";
import { Wordmark } from "../ui/Wordmark";
import "./landing.css";

export function Landing() {
  const { t } = useI18n();
  return (
    <div className="landing">
      <header>
        <Wordmark />
        <LanguageSwitch />
      </header>
      <main className="hero">
        <div className="invitation">
          <h1>{t("Make room for")}<br /> {t("better living.")}</h1>
          <p>{t("Discover furniture that fits your space and bring your interior ideas to life.")}</p>
          <a className="primary" href="/planner">{t("Start planning")}</a>
        </div>
        <div className="watercolor" role="img" aria-label={t("Watercolor of a sunlit timber house surrounded by trees")} />
      </main>
    </div>
  );
}
