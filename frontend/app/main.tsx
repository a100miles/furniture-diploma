import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { I18nProvider } from "./i18n";
import { Application } from "./Application";
import { ScrollSlider } from "./ui/ScrollSlider";
import "./base.css";

createRoot(document.getElementById("root")!).render(
  <StrictMode><I18nProvider><Application /><ScrollSlider /></I18nProvider></StrictMode>,
);
