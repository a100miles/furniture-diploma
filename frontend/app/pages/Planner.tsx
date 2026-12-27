import { useState, useSyncExternalStore } from "react";
import { Estimate } from "../features/Estimate";
import { useI18n } from "../i18n";
import { Drawer } from "../ui/Drawer";
import { NavBar } from "../ui/NavBar";
import { Settings } from "../features/Settings";
import { PlanAnalyzer } from "../features/PlanAnalyzer";
import { Discovery, Search } from "../features/Discovery";
import { AiDiscovery } from "../features/AiDiscovery";
import { CatalogDiscovery } from "../features/CatalogDiscovery";
import { Workspace } from "../features/room/Workspace";
import { sampleRecommendations, type Category } from "../services/catalog";
import { useCatalog } from "../state/useCatalog";
import { useDiscovery } from "../state/useDiscovery";
import { useArrange } from "../state/useArrange";
import { useProject } from "../state/useProject";
import { useWalls } from "../state/useWalls";
import { ProjectControls } from "../features/Projects";
import { loadCurrent, type SavedProject } from "../services/projectStore";
import "./planner.css";

const compact = matchMedia("(max-width: 980px)");
function watchSize(notify: () => void) {
  compact.addEventListener("change", notify);
  return () => compact.removeEventListener("change", notify);
}

export default function Planner() {
  const [session, setSession] = useState(() => ({ ...loadCurrent(), version: 0, projects: location.hash === "#projects" }));
  return <PlannerSession key={session.version} initial={session.entry} error={session.error} projects={session.projects}
    switchTo={entry => setSession({ entry, version: session.version + 1, error: "", projects: false })} />;
}

function PlannerSession({ initial, error, projects, switchTo }: {
  initial: SavedProject | null; error: string; projects: boolean; switchTo: (entry: SavedProject | null) => void;
}) {
  const { t } = useI18n();
  const [expanded, setExpanded] = useState(false);
  const compactScreen = useSyncExternalStore(watchSize, () => compact.matches);
  const mobile = expanded || compactScreen;
  const editor = useProject(initial, error);
  const walls = useWalls(editor);
  const [settings, setSettings] = useState(true);
  const [category, setCategory] = useState<Category | "">("");
  const [query, setQuery] = useState("");
  const [collapsed, setCollapsed] = useState(false);
  const [drawer, setDrawer] = useState<"setup" | "browse" | null>(null);
  const [analyzing, setAnalyzing] = useState(false);
  const ai = useDiscovery(editor, category);
  const arranging = useArrange(editor);
  const catalog = useCatalog(editor.project, category, ai.mode === "catalog", ai.source);
  const closeDrawer = () => setDrawer(null);
  const { room, budget, style } = editor.project;

  function browse() {
    if (mobile) setDrawer("browse");
    else setCollapsed(false);
  }

  const setup = <Settings editor={editor} walls={walls} category={category} analyze={() => { closeDrawer(); setAnalyzing(true); }}
    close={mobile ? undefined : () => setSettings(false)} filter={c => { setCategory(c); browse(); }} />;
  const close = mobile ? undefined : () => setCollapsed(true);
  // The demo catalogue stays available and is labelled as such. AI results are never mixed in.
  const discovery = ai.mode === "ai"
    ? <AiDiscovery discovery={ai} editor={editor} close={close}
      add={offer => { if (editor.add(offer.item, offer.placement)) closeDrawer(); }}
      addSet={offers => {
        if (editor.addSet(offers.map(o => ({ product: o.item, spot: o.placement })))) closeDrawer();
      }} />
    : ai.mode === "catalog"
    ? <CatalogDiscovery catalog={catalog} source={ai.source} left={budget - editor.total} close={close}
      demo={() => ai.choose("demo")} add={item => { if (editor.add(item)) closeDrawer(); }} />
    : <Discovery results={sampleRecommendations({ room, budget, style, category, query })} query={query}
      key={JSON.stringify([category, query, style, budget, room])}
      close={close}
      clear={() => setQuery("")}
      add={item => { if (editor.add(item)) closeDrawer(); }} />;
  const activeQuery = ai.mode === "ai" ? ai.query : ai.mode === "catalog" ? catalog.query : query;

  return (
    <div className="planner">
      <NavBar here="studio"><div className="planner-bar">
        <ProjectControls editor={editor} switchTo={switchTo} initiallyOpen={projects} />
        <div className="saving">
          <Estimate editor={editor} />
        </div>
      </div></NavBar>
      {analyzing && <PlanAnalyzer editor={editor} source={ai.source} indexed={ai.indexed} close={() => setAnalyzing(false)} />}
      <div className="desk">
        {!mobile && settings && <aside aria-label={t("Room settings")}>{setup}</aside>}
        <main>
          <Workspace editor={editor} walls={walls} arranging={arranging} expanded={expanded} expand={() => setExpanded(!expanded)}
            setup={mobile || !settings ? () => mobile ? setDrawer("setup") : setSettings(true) : undefined}
            browse={mobile || collapsed ? browse : undefined} />
          <div hidden={expanded}><Search ai={ai} count={editor.project.items.length} arranging={arranging} query={activeQuery} compact={mobile}
            request={(text, refine) => {
              if (ai.mode === "ai") (refine ? ai.refine : ai.search)(text);
              else if (ai.mode === "catalog") catalog.search(text);
              else setQuery(text);
              browse();
            }} /></div>
        </main>
        {!mobile && !collapsed && <aside aria-label={t("Furniture recommendations")}>{discovery}</aside>}
        {mobile && drawer && <Drawer key={drawer} title={drawer === "setup" ? t("Room settings") : t("Recommendations")}
          close={closeDrawer}>{drawer === "setup" ? setup : discovery}{editor.message && <p className="drawer-message" role="status">{t(editor.message)}</p>}</Drawer>}
      </div>
    </div>
  );
}
