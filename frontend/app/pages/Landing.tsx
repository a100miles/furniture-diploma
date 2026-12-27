import type { MouseEventHandler } from "react";
import { Footer } from "../ui/Footer";
import { GlassLink } from "../ui/GlassLink";
import { Icon } from "../ui/Icon";
import { useI18n } from "../i18n";
import { LivingPicture } from "../ui/LivingPicture";
import { NavBar } from "../ui/NavBar";
import { Possibilities } from "./Possibilities";
import "./landing.css";

export function Landing({ open }: { open: MouseEventHandler<HTMLAnchorElement> }) {
  const { t } = useI18n();
  return (
    <div className="landing">
      <NavBar here="home" open={open} />
      <main>
        <div className="hero">
          <div className="invitation">
            <h1>{t("Make room for")}<br /> <em>{t("better living.")}</em></h1>
            <p>{t("Discover furniture that fits your space and bring your interior ideas to life.")}</p>
            <GlassLink href="/planner" onClick={open}>{t("Start planning")}<Icon name="arrow" /></GlassLink>
          </div>
          <div className="scene">
            <LivingPicture className="watercolor" video="/hero_video.mp4" label={t("Watercolor of a sunlit timber house surrounded by trees")} />
            <i className="nightfall" />
          </div>
          <a className="more" href="#possibilities" aria-label={t("See what you can do")} title={t("See what you can do")}><Icon name="down" size={24} /></a>
        </div>
        <Possibilities start={open} />
      </main>
      <Footer />
    </div>
  );
}
