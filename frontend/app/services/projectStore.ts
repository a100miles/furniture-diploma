import { tr } from "../i18n";
import { defaultRates } from "./estimate";
import { compact, emptyProject, readProject, type Project } from "./projects";

const legacy = "arca.sample-project.v1";
const key = "aula.projects.v2";
type StorageAccess = Pick<Storage, "getItem" | "setItem">;
export type SavedProject = { id: string; name: string; updated: number; project: Project };
type Library = { active: string | null; entries: SavedProject[]; damagedLegacy?: boolean };
export class StaleProject extends Error {}
export class SaveError extends Error {}

function uid() {
  return crypto.getRandomValues(new Uint32Array(4)).join("-");
}

function read(storage: StorageAccess): Library {
  const raw = storage.getItem(key);
  if (raw === null) {
    // Import on the first successful write. The original remains a backup, even after deletion.
    const old = storage.getItem(legacy);
    if (old === null) return { active: null, entries: [] };
    try {
      const project = readProject(old);
      return { active: "legacy", entries: [{ id: "legacy", name: tr("My room"), updated: 0, project }] };
    } catch {
      return { active: null, entries: [], damagedLegacy: true };
    }
  }
  const book: Library = JSON.parse(raw);
  if (!Array.isArray(book.entries) || book.entries.some(e => !e || !e.id || typeof e.id !== "string" ||
      typeof e.name !== "string" || !Number.isSafeInteger(e.updated)) ||
      new Set(book.entries.map(e => e.id)).size !== book.entries.length) throw new Error("Invalid project list");
  return book;
}

function validate(entry: SavedProject): SavedProject {
  return { ...entry, project: readProject(JSON.stringify(entry.project)) };
}

function resolve(book: Library, previous: SavedProject) {
  const found = book.entries.find(e => e.id === previous.id);
  if (!found || found.updated !== previous.updated) throw new StaleProject();
  return found;
}

/** One atomic browser write commits both the current ID and its content. Read fresh on
 * each operation so a stale tab cannot silently replace another project's changes. */
export function projectStore(storage: StorageAccess) {
  function commit(book: Library) {
    storage.setItem(key, JSON.stringify(book));
  }
  function save(project: Project, name: string, prior: SavedProject | null = null, activate = true) {
    const book = read(storage);
    if (prior) resolve(book, prior);
    const next = validate({
      id: prior?.id ?? uid(), name: name.trim(),
      updated: Math.max(Date.now(), (prior?.updated ?? 0) + 1),
      project: compact({ ...project, rates: project.rates ?? defaultRates }),
    });
    book.entries = [next, ...book.entries.filter(e => e.id !== next.id)];
    if (activate) book.active = next.id;
    commit(book);
    return next;
  }
  return {
    save,
    current() {
      const book = read(storage);
      if (book.damagedLegacy && !book.entries.length) throw new Error("Invalid project");
      const current = book.entries.find(e => e.id === book.active);
      return current ? validate(current) : null;
    },
    list() {
      const entries: SavedProject[] = [];
      const book = read(storage);
      let damaged = book.damagedLegacy ? 1 : 0;
      for (const entry of book.entries) {
        try { entries.push(validate(entry)); } catch { damaged++; }
      }
      return { entries, damaged };
    },
    create: (name: string) => save(emptyProject, name),
    duplicate: (entry: SavedProject, name: string) => save(entry.project, name, null, false),
    rename: (entry: SavedProject, name: string) => save(entry.project, name, entry, false),
    open(entry: SavedProject) {
      const book = read(storage);
      const found = validate(resolve(book, entry));
      book.active = found.id;
      commit(book);
      return found;
    },
    remove(entry: SavedProject) {
      const book = read(storage);
      resolve(book, entry);
      book.entries = book.entries.filter(e => e.id !== entry.id);
      if (book.active === entry.id) book.active = null;
      commit(book);
    },
  };
}

export const localProjects = () => projectStore(localStorage);
export function loadCurrent() {
  try { return { entry: localProjects().current(), error: "" }; }
  catch { return { entry: null, error: tr("Couldn’t open the local save. Starting with an empty room.") }; }
}
