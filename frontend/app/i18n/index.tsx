import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { ru } from "./ru";

/**
 * Interface languages. English text is the key: a string missing from a dictionary shows in
 * English, and i18n.test.ts fails for any t() or tn() call in the source without a translation.
 */
export type Lang = "en" | "ru";
export const LANGS: { id: Lang; label: string; name: string }[] = [
  { id: "en", label: "EN", name: "English" },
  { id: "ru", label: "RU", name: "Русский" },
];
const dictionaries: Record<Lang, Record<string, string>> = { en: {}, ru };
type Vars = Record<string, string | number>;
const storageKey = "aula.lang";

function initialLang(): Lang {
  try {
    const stored = localStorage.getItem(storageKey);
    if (stored === "en" || stored === "ru") return stored;
  } catch { /* storage blocked: fall through */ }
  return typeof navigator !== "undefined" && /^(ru|kk)\b/i.test(navigator.language) ? "ru" : "en";
}

function fill(text: string, vars?: Vars) {
  return vars ? text.replace(/\{(\w+)\}/g, (match, name) => name in vars ? String(vars[name]) : match) : text;
}

/** One string in a language, with {name} placeholders filled. */
export function translate(lang: Lang, text: string, vars?: Vars) {
  const dictionary = dictionaries[lang];
  // Room names come from plan text in any case: "KITCHEN" and "kitchen" find "Kitchen".
  const found = dictionary[text] ?? dictionary[text.charAt(0).toUpperCase() + text.slice(1).toLowerCase()];
  return fill(found ?? text, vars);
}

/**
 * A count with the right plural form. English gives one and other; the dictionary entry is keyed
 * "one|other" and lists the language's forms, for Russian "one|few|many".
 */
export function translatePlural(lang: Lang, n: number, one: string, other: string, vars?: Vars) {
  const all = { n, ...vars };
  const entry = dictionaries[lang][`${one}|${other}`];
  if (!entry) return fill(n === 1 ? one : other, all);
  const forms = entry.split("|");
  const rule = new Intl.PluralRules(lang).select(n);
  const index = rule === "one" ? 0 : rule === "few" ? 1 : forms.length - 1;
  return fill(forms[Math.min(index, forms.length - 1)], all);
}

/** The language in use, for code outside React that builds messages. */
let active: Lang = initialLang();
export const currentLang = () => active;

const Context = createContext<{ lang: Lang; setLang: (lang: Lang) => void }>({ lang: active, setLang: () => {} });

export function I18nProvider({ children }: { children: ReactNode }) {
  const [lang, setLang] = useState<Lang>(active);
  active = lang;
  useEffect(() => {
    document.documentElement.lang = lang;
    try { localStorage.setItem(storageKey, lang); } catch { /* not saved: still applies now */ }
  }, [lang]);
  const value = useMemo(() => ({ lang, setLang }), [lang]);
  return <Context.Provider value={value}>{children}</Context.Provider>;
}

export function useI18n() {
  const { lang, setLang } = useContext(Context);
  return useMemo(() => ({
    lang, setLang,
    t: (text: string, vars?: Vars) => translate(lang, text, vars),
    tn: (n: number, one: string, other: string, vars?: Vars) => translatePlural(lang, n, one, other, vars),
    /** Locale for numbers and dates. */
    locale: lang === "ru" ? "ru-RU" : "en-GB",
  }), [lang, setLang]);
}

export type T = ReturnType<typeof useI18n>["t"];

/** t() and tn() for code outside React: services and state hooks, in the language in use now. */
export const tr = (text: string, vars?: Vars) => translate(active, text, vars);
export const trn = (n: number, one: string, other: string, vars?: Vars) => translatePlural(active, n, one, other, vars);
