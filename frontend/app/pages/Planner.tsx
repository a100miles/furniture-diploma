import { useState, useSyncExternalStore } from "react";
import { Wordmark } from "../ui/Wordmark";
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
import { stores } from "../services/listing";
import { useProject } from "../state/useProject";
import "./planner.css";

const compact = matchMedia("(max-width: 980px)");
function watchSize(notify: () => void) {
  compact.addEventListener("change", notify);
  return () => compact.removeEventListener("change", notify);
}

export default function Planner() {
  const mobile = useSyncExternalStore(watchSize, () => compact.matches);
  const editor = useProject();
  const [category, setCategory] = useState<Category | "">("");
  const [query, setQuery] = useState("");
  const [collapsed, setCollapsed] = useState(false);
  const [drawer, setDrawer] = useState<"setup" | "browse" | null>(null);
  const [analyzing, setAnalyzing] = useState(false);
  const ai = useDiscovery(editor, category);
  const catalog = useCatalog(editor.project, category, ai.mode === "catalog");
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
    ? <CatalogDiscovery catalog={catalog} source={ai.info?.source} left={budget - editor.total} close={close}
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
        <h1>Room Planner</h1>
        <div className="saving">
          <span>{editor.isSaved ? "Saved in this browser" : "Saves in this browser"}</span>
          <button className="primary" onClick={editor.save}>
            {editor.isSaved ? <><Icon name="check" size={17} /> Saved</> : "Save project"}
          </button>
        </div>
      </header>
      {analyzing && <PlanAnalyzer editor={editor} close={() => setAnalyzing(false)} />}
      <div className="desk">
        {!mobile && <aside aria-label="Room settings">{setup}</aside>}
        <main>
          {mobile && <div className="mobile-actions">
            <button onClick={() => setDrawer("setup")}><Icon name="filters" size={18} /> Room settings</button>
            <button onClick={browse}><Icon name="sofa" size={19} /> Furniture</button>
          </div>}
          <Workspace editor={editor} showPanel={!mobile && collapsed ?
            <IconButton icon="panel" label="Open recommendations" onClick={browse} /> : null} />
          <Search key={`${ai.mode}:${activeQuery}`} query={activeQuery} compact={mobile}
            modes={ai.configured ? { mode: ai.mode, choose: ai.choose,
              store: ai.info ? stores[ai.info.source] : "Marketplace" } : undefined}
            request={text => {
              if (ai.mode === "ai") ai.search(text);
              else if (ai.mode === "catalog") catalog.search(text);
              else setQuery(text);
              browse();
            }} />
        </main>
        {!mobile && !collapsed && <aside aria-label="Furniture recommendations">{discovery}</aside>}
        {mobile && drawer && <Drawer key={drawer} title={drawer === "setup" ? "Room settings" : "Recommendations"}
          close={closeDrawer}>{drawer === "setup" ? setup : discovery}</Drawer>}
      </div>
    </div>
  );
}
