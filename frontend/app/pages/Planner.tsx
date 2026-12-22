import { useState, useSyncExternalStore } from "react";
import { Estimate } from "../features/Estimate";
import { Wordmark } from "../ui/Wordmark";
import { LanguageSwitch } from "../ui/LanguageSwitch";
import { useI18n } from "../i18n";
import { Icon, IconButton } from "../ui/Icon";
import { Drawer } from "../ui/Drawer";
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
import "./planner.css";

const compact = matchMedia("(max-width: 980px)");
function watchSize(notify: () => void) {
  compact.addEventListener("change", notify);
  return () => compact.removeEventListener("change", notify);
}

export default function Planner() {
  const { t } = useI18n();
  const mobile = useSyncExternalStore(watchSize, () => compact.matches);
  const editor = useProject();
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

  const setup = <Settings editor={editor} category={category} analyze={() => { closeDrawer(); setAnalyzing(true); }}
    filter={c => { setCategory(c); browse(); }} />;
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
      add={item => { editor.add(item); closeDrawer(); }} />;
  const activeQuery = ai.mode === "ai" ? ai.query : ai.mode === "catalog" ? catalog.query : query;

  return (
    <div className="planner">
      <header className="planner-bar">
        <Wordmark />
        <h1>{t("Room Planner")}</h1>
        <div className="saving">
          <span>{editor.isSaved ? t("Saved in this browser") : t("Saves in this browser")}</span>
          <LanguageSwitch />
          <Estimate editor={editor} />
          <button className="primary" onClick={editor.save}>
            {editor.isSaved ? <><Icon name="check" size={17} /> {t("Saved")}</> : t("Save project")}
          </button>
        </div>
      </header>
      {analyzing && <PlanAnalyzer editor={editor} source={ai.source} indexed={ai.indexed} close={() => setAnalyzing(false)} />}
      <div className="desk">
        {!mobile && <aside aria-label={t("Room settings")}>{setup}</aside>}
        <main>
          {mobile && <div className="mobile-actions">
            <button onClick={() => setDrawer("setup")}><Icon name="filters" size={18} /> {t("Room settings")}</button>
            <button onClick={browse}><Icon name="sofa" size={19} /> {t("Furniture")}</button>
          </div>}
          <Workspace editor={editor} arranging={arranging} showPanel={!mobile && collapsed ?
            <IconButton icon="panel" label={t("Open recommendations")} onClick={browse} /> : null} />
          <Search ai={ai} count={editor.project.items.length} arranging={arranging} query={activeQuery} compact={mobile}
            request={(text, refine) => {
              if (ai.mode === "ai") (refine ? ai.refine : ai.search)(text);
              else if (ai.mode === "catalog") catalog.search(text);
              else setQuery(text);
              browse();
            }} />
        </main>
        {!mobile && !collapsed && <aside aria-label={t("Furniture recommendations")}>{discovery}</aside>}
        {mobile && drawer && <Drawer key={drawer} title={drawer === "setup" ? t("Room settings") : t("Recommendations")}
          close={closeDrawer}>{drawer === "setup" ? setup : discovery}</Drawer>}
      </div>
    </div>
  );
}
