import { createContext, useContext, useMemo, useState, type ReactNode } from "react";
import en from "./en.json";

// Every text on screen comes from a translation file (decision 39). English
// is the reference: its keys are the only keys. Another language is one more
// file with the same keys, added to LANGUAGES.
export type TextKey = keyof typeof en;
type Texts = Record<TextKey, string>;

export const LANGUAGES = { en } satisfies Record<string, Texts>;
export type Language = keyof typeof LANGUAGES;

export const LANGUAGE_KEY = "aleogr.language";
const DEFAULT_LANGUAGE: Language = "en";

type I18nState = {
  language: Language;
  setLanguage(language: Language): void;
  t(key: TextKey, values?: Record<string, string | number>): string;
};

const I18nContext = createContext<I18nState | null>(null);

function isLanguage(value: unknown): value is Language {
  return typeof value === "string" && Object.hasOwn(LANGUAGES, value);
}

function remembered(): Language {
  try {
    const value = window.localStorage.getItem(LANGUAGE_KEY);
    return isLanguage(value) ? value : DEFAULT_LANGUAGE;
  } catch {
    return DEFAULT_LANGUAGE;
  }
}

export function translate(
  texts: Texts,
  key: TextKey,
  values: Record<string, string | number> = {},
): string {
  return texts[key].replace(/\{(\w+)\}/g, (whole, name: string) =>
    Object.hasOwn(values, name) ? String(values[name]) : whole,
  );
}

export function I18nProvider({ children }: { children: ReactNode }) {
  const [language, setLanguageState] = useState<Language>(remembered);

  const state = useMemo<I18nState>(
    () => ({
      language,
      setLanguage(next) {
        setLanguageState(next);
        try {
          window.localStorage.setItem(LANGUAGE_KEY, next);
        } catch {
          // The choice still holds for this visit.
        }
      },
      t: (key, values) => translate(LANGUAGES[language], key, values),
    }),
    [language],
  );

  // The language of the page follows the choice, for screen readers.
  document.documentElement.lang = language;

  return <I18nContext.Provider value={state}>{children}</I18nContext.Provider>;
}

export function useI18n(): I18nState {
  const state = useContext(I18nContext);
  if (!state) throw new Error("useI18n needs an I18nProvider above it");
  return state;
}
