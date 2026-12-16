import { useSyncExternalStore } from 'react';
import en from './en.json';
import ru from './ru.json';

export type Lang = 'en' | 'ru';
type Vars = Record<string, string | number>;

const dictionaries: Record<Lang, Record<string, string>> = { en, ru };

let current: Lang = 'en';
let version = 0;
const listeners = new Set<() => void>();

function systemLanguage(): Lang {
  const nav = typeof navigator !== 'undefined' ? navigator.language : '';
  return nav.toLowerCase().startsWith('ru') ? 'ru' : 'en';
}

/** Sets the UI language; '' follows the system language. */
export function setLanguage(lang: Lang | ''): void {
  current = lang === '' ? systemLanguage() : lang;
  version++;
  listeners.forEach((l) => l());
}

export function t(key: string, vars?: Vars): string {
  const text = dictionaries[current][key] ?? dictionaries.en[key] ?? key;
  if (!vars) return text;
  return text.replace(/\{(\w+)\}/g, (m, name: string) =>
    name in vars ? String(vars[name]) : m,
  );
}

/** Picks `<key>_<category>` (one/few/many/other) for the count and substitutes {count}. */
export function tp(key: string, count: number, vars?: Vars): string {
  const cat = new Intl.PluralRules(current).select(count);
  const k = `${key}_${cat}`;
  const name = k in dictionaries[current] || k in dictionaries.en ? k : `${key}_other`;
  return t(name, { ...vars, count });
}

function subscribe(l: () => void): () => void {
  listeners.add(l);
  return () => listeners.delete(l);
}

/** Returns t and re-renders the component when the language changes. */
export function useT(): typeof t {
  useSyncExternalStore(subscribe, () => version);
  return t;
}

setLanguage('');
