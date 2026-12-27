import type { MouseEvent, MouseEventHandler, ReactNode } from "react";
import { useI18n } from "../i18n";
import { GlassLink } from "./GlassLink";
import { Icon } from "./Icon";
import { setTheme, useTheme } from "./theme";
import "./navbar.css";

/** The bar across the top of every page. open: follows a link without loading the site again; the studio leaves
 * it out, so that unsaved changes are written first. children: the page's own controls. */
export function NavBar({ here, open, children }: {
  here: "home" | "about" | "studio"; open?: MouseEventHandler<HTMLAnchorElement>; children?: ReactNode;
}) {
  const { t } = useI18n();
  const dark = useTheme() === "dark", other = dark ? t("Light theme") : t("Dark theme");
  // The link to the page you are on must not reload it.
  const stay = (event: MouseEvent) => {
    if (!event.ctrlKey && !event.metaKey && !event.shiftKey && !event.altKey) event.preventDefault();
  };
  return <header className="navbar">
    <nav aria-label={t("Main navigation")}>
      {([["home", "/", t("Home")], ["about", "/about", t("About us")]] as const).map(([page, href, label]) =>
        <a key={page} href={href} aria-current={here === page ? "page" : undefined} onClick={here === page ? stay : open}
          aria-label={label} title={label}><Icon name={page} size={23} /></a>)}
      <div className="navbar-tools">{children}</div>
      <button type="button" className="theme-switch" onClick={() => setTheme(dark ? "light" : "dark")} aria-label={other} title={other}>
        <Icon name={dark ? "sun" : "moon"} size={23} />
      </button>
      {here !== "studio" && <>
        <a href="/planner#projects" aria-label={t("My projects")} title={t("My projects")}><Icon name="folder" size={23} /></a>
        <GlassLink className="studio" href="/planner" onClick={open}>{t("Open studio")}</GlassLink>
      </>}
    </nav>
  </header>;
}
