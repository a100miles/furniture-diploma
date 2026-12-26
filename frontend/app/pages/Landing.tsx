import type { MouseEventHandler } from "react";
import { Icon } from "../ui/Icon";
import { useI18n } from "../i18n";
import { Wordmark } from "../ui/Wordmark";
import "./landing.css";

export function Landing({ start }: { start: MouseEventHandler<HTMLAnchorElement> }) {
  const { t } = useI18n();
  return (
    <div className="landing">
      <header>
        <Wordmark />
        <nav><a href="/planner#projects" aria-label={t("My projects")} title={t("My projects")}><Icon name="folder" size={23} /></a></nav>
      </header>
      <main className="hero">
        <div className="invitation">
          <h1>{t("Make room for")}<br /> {t("better living.")}</h1>
          <p>{t("Discover furniture that fits your space and bring your interior ideas to life.")}</p>
          <a className="primary" href="/planner" onClick={start}>{t("Start planning")}<Icon name="arrow" /></a>
        </div>
        <div className="watercolor" role="img" aria-label={t("Watercolor of a sunlit timber house surrounded by trees")} />
      </main>
    </div>
  );
}
