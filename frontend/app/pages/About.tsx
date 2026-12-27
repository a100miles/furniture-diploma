import type { MouseEventHandler } from "react";
import { useI18n } from "../i18n";
import { Footer } from "../ui/Footer";
import { GlassLink } from "../ui/GlassLink";
import { Icon } from "../ui/Icon";
import { NavBar } from "../ui/NavBar";
import { TeamPlan } from "./TeamPlan";
import "./about.css";

/** Off the site for now: Application.tsx has no address for it, and NavBar.tsx no icon. */
export function About({ open }: { open: MouseEventHandler<HTMLAnchorElement> }) {
  const { t } = useI18n();
  // The numbers come from docs/ai-service.md (sections 7 and 9) and docs/relevance-evidence.md.
  const works = [
    t("Reads room sizes from a picture of a floor plan. On half of the real drawings we tested, it was off by less than 5%."),
    t("Takes a request in your own words and picks from 4,084 pieces at Mebel.kz, with their real sizes and prices."),
    t("Arranges them the way designers do. In rooms it had never seen, 82 of 100 pieces landed where the designer had put them. With fixed rules alone it was 48."),
    t("Shows the room in 3D, so you can move things around before you buy them."),
  ];
  const missing = [
    t("Live prices and stock. What you see now was collected on 23 October 2026."),
    t("Dining tables, lamps and rugs. The catalogue does not have them yet."),
    t("Floor plans from Kazakhstan. The real ones we have tested so far are Finnish."),
    t("Rooms that are not rectangles, and furniture that stands at an angle."),
  ];
  return <div className="landing about">
    <NavBar here="about" open={open} />
    <main>
      <div className="about-opening">
        <h1>{t("Three students,")} <em>{t("one floor plan.")}</em></h1>
        <p>{t("aula is our diploma project. It finds furniture that fits your room and your budget, and arranges it for you. Step into a room to see who builds what.")}</p>
      </div>
      <TeamPlan />
      <section className="about-why">
        <h2>{t("We asked five people how they choose furniture.")} <em>{t("Two had ended up with a chair that was too big.")}</em></h2>
        <p>{t("A shop shows one piece at a time. Whether it fits, leaves space to walk and keeps the whole set within budget is left to your imagination. aula measures instead.")}</p>
      </section>
      <section className="about-state">
        <div>
          <h2>{t("Works today")}</h2>
          <ul data-done="true">{works.map(text => <li key={text}><Icon name="done" size={26} />{text}</li>)}</ul>
        </div>
        <div>
          <h2>{t("Still to do")}</h2>
          <ul>{missing.map(text => <li key={text}><Icon name="todo" size={26} />{text}</li>)}</ul>
        </div>
      </section>
      <section className="yours">
        <h2>{t("Now")} <em>{t("your room.")}</em></h2>
        <GlassLink href="/planner" onClick={open}>{t("Start planning")}<Icon name="arrow" /></GlassLink>
      </section>
    </main>
    <p className="credits">{t("Trained on SpatialLM-Dataset (CC BY-NC 4.0), CubiCasa5K (CC BY-NC-SA 4.0) and ResPlan (CC BY 4.0). 3D models from Amazon Berkeley Objects (CC BY 4.0).")}</p>
    <Footer />
  </div>;
}
