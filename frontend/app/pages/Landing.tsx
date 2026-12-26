import type { MouseEventHandler } from "react";
import { Footer } from "../ui/Footer";
import { GlassLink } from "../ui/GlassLink";
import { Icon } from "../ui/Icon";
import { useI18n } from "../i18n";
import { LivingPicture } from "../ui/LivingPicture";
import { NavBar } from "../ui/NavBar";
import "./landing.css";

export function Landing({ start }: { start: MouseEventHandler<HTMLAnchorElement> }) {
  const { t } = useI18n();
  return (
    <div className="landing">
      <NavBar here="home" openStudio={start}>
        <a className="projects-link" href="/planner#projects" aria-label={t("My projects")} title={t("My projects")}><Icon name="folder" size={23} /></a>
      </NavBar>
      <main className="hero">
        <div className="invitation">
          <h1>{t("Make room for")}<br /> <em>{t("better living.")}</em></h1>
          <p>{t("Discover furniture that fits your space and bring your interior ideas to life.")}</p>
          <GlassLink href="/planner" onClick={start}>{t("Start planning")}<Icon name="arrow" /></GlassLink>
        </div>
        <div className="scene">
          <LivingPicture className="watercolor" video="/hero_video.mp4" label={t("Watercolor of a sunlit timber house surrounded by trees")} />
        </div>
      </main>
      <Footer />
    </div>
  );
}
