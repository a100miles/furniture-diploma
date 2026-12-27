import { describe, expect, it, vi } from "vitest";
import { label } from "../../src/lib/format";
import { STYLES } from "../../src/lib/types";
import { categories, products } from "../services/catalog";
import { decorKinds } from "../services/decor";
import { floors } from "../services/floors";
import { WALLS } from "../services/openings";
import { translate, translatePlural } from ".";
import { ru } from "./ru";

// Source text of every app module, tests excluded.
const files = Object.entries(import.meta.glob<string>("../**/*.{ts,tsx}", { query: "?raw", import: "default", eager: true }))
  .filter(([path]) => !/\.test\./.test(path)).map(([, text]) => text);

/** Every literal passed to t, tr, translate, tn or trn in the app. */
function keys() {
  const found = new Set<string>();
  for (const text of files) {
    for (const m of text.matchAll(/(?:\b(?:t|tr)\(|\btranslate\(currentLang\(\),)\s*"((?:[^"\\]|\\.)*)"/g)) found.add(m[1]);
    for (const m of text.matchAll(/\b(?:tn|trn)\([^,]+,\s*"((?:[^"\\]|\\.)*)",\s*"((?:[^"\\]|\\.)*)"/g)) {
      found.add(`${m[1]}|${m[2]}`);
    }
  }
  return [...found];
}

/** Text that reaches t() through a variable: labels, demo products and estimate lines. */
const dynamic = [
  ...categories, ...STYLES.map(label), ...WALLS.map(label),
  ...["width", "length", "height"].map(label), ...["closet", "bathroom", "living", "bedroom", "hall", "balcony", "kitchen"].map(label),
  ...Object.values(products).flatMap(p => [p.name, p.finish]),
  ...Object.values(floors).flatMap(f => [f.label, f.group]),
  ...Object.values(decorKinds).map(k => k.label), "Lamps", "Rugs", "Pictures and mirrors", "Plants and vases", "Dining and seats",
  "Paint walls", "Paint ceilings", "Lay laminate", "Fit skirting", "Белоснежка · 15 kg",
  "Floorpan Indigo LM-024 · {n} packs", "m²", "m", "tins", ...WALLS,
];

it("opens in English even with a Russian browser and a previous Russian preference", async () => {
  vi.stubGlobal("navigator", { language: "ru-RU" });
  vi.stubGlobal("localStorage", { getItem: () => "ru" });
  try {
    vi.resetModules();
    const { currentLang } = await import(".");
    expect(currentLang()).toBe("en");
  } finally {
    vi.unstubAllGlobals();
  }
});

describe("Russian dictionary", () => {
  it("translates every string the interface shows", () => {
    const all = [...keys(), ...dynamic];
    expect(all.length).toBeGreaterThan(300);
    expect(all.filter(key => !(key in ru))).toEqual([]);
  });

  it("keeps every placeholder of the English text", () => {
    const names = (text: string) => [...text.matchAll(/\{(\w+)\}/g)].map(m => m[1]).sort();
    for (const [key, value] of Object.entries(ru)) {
      const forms = key.includes("|") ? value.split("|") : [value];
      if (key.includes("|")) expect(forms, key).toHaveLength(3);
      for (const form of forms) expect(names(form), key).toEqual(names(key.split("|")[0]));
    }
  });

  it("keeps every phrase of the main page that can be clicked", () => {
    const phrases = (text: string) => [...text.matchAll(/\[(\w+):[^\]]+\]/g)].map(m => m[1]).sort();
    expect(Object.keys(ru).flatMap(phrases).length).toBeGreaterThan(5);
    for (const [key, value] of Object.entries(ru)) expect(phrases(value), key).toEqual(phrases(key));
  });
});

describe("translate", () => {
  it("fills placeholders and falls back to English", () => {
    expect(translate("ru", "{w} × {l} m", { w: 3, l: 4 })).toBe("3 × 4 м");
    expect(translate("ru", "Not in the dictionary {n}", { n: 1 })).toBe("Not in the dictionary 1");
    expect(translate("en", "Door {n}", { n: 2 })).toBe("Door 2");
  });

  it("finds room names in any case", () => {
    expect(translate("ru", "KITCHEN")).toBe("Кухня");
    expect(translate("ru", "living room")).toBe("Гостиная");
  });

  it("picks Russian plural forms", () => {
    const rooms = (n: number) => translatePlural("ru", n, "{n} room", "{n} rooms");
    expect([1, 2, 5, 11, 21, 22].map(rooms)).toEqual(
      ["1 комната", "2 комнаты", "5 комнат", "11 комнат", "21 комната", "22 комнаты"]);
    expect(translatePlural("en", 1, "{n} room", "{n} rooms")).toBe("1 room");
    expect(translatePlural("en", 3, "{n} room", "{n} rooms")).toBe("3 rooms");
  });
});
