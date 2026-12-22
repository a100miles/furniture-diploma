import { lazy, StrictMode, Suspense } from "react";
import { createRoot } from "react-dom/client";
import { Landing } from "./pages/Landing";
import { I18nProvider, translate, currentLang } from "./i18n";
import "./base.css";

const Planner = lazy(() => import("./pages/Planner"));
const isPlanner = /^\/planner\/?$/.test(location.pathname);
if (isPlanner) document.title = translate(currentLang(), "Room Planner");

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <I18nProvider>
      <Suspense fallback={<p className="loading" role="status">{translate(currentLang(), "Opening room…")}</p>}>
        {isPlanner ? <Planner /> : <Landing />}
      </Suspense>
    </I18nProvider>
  </StrictMode>,
);
