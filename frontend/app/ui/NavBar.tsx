import type { MouseEvent, MouseEventHandler, ReactNode } from "react";
import { useI18n } from "../i18n";
import { GlassLink } from "./GlassLink";
import { Icon } from "./Icon";
import "./navbar.css";

/** The bar across the top of both pages. children: the page's own controls.
 * The studio link is left out in the studio itself. */
export function NavBar({ here, openStudio, children }: {
  here: "home" | "studio"; openStudio?: MouseEventHandler<HTMLAnchorElement>; children?: ReactNode;
}) {
  const { t } = useI18n();
  // The link to the page you are on must not reload it.
  const stay = (event: MouseEvent) => {
    if (!event.ctrlKey && !event.metaKey && !event.shiftKey && !event.altKey) event.preventDefault();
  };
  return <header className="navbar">
    <nav aria-label={t("Main navigation")}>
      <a href="/" aria-current={here === "home" ? "page" : undefined} onClick={here === "home" ? stay : undefined}
        aria-label={t("Home")} title={t("Home")}><Icon name="home" size={23} /></a>
      <div className="navbar-tools">{children}</div>
      {here === "home" && <GlassLink className="studio" href="/planner" onClick={openStudio}>{t("Open studio")}</GlassLink>}
    </nav>
  </header>;
}
