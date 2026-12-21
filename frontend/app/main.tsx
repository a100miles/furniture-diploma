import { lazy, StrictMode, Suspense } from "react";
import { createRoot } from "react-dom/client";
import { Landing } from "./pages/Landing";
import "./base.css";

const Planner = lazy(() => import("./pages/Planner"));
const isPlanner = /^\/planner\/?$/.test(location.pathname);
if (isPlanner) document.title = "Room Planner";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <Suspense fallback={<p className="loading" role="status">Opening room…</p>}>
      {isPlanner ? <Planner /> : <Landing />}
    </Suspense>
  </StrictMode>,
);
