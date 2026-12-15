import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { ROLES, cssVariable, scheme } from "./scheme";

export const THEMES = ["system", "light", "dark"] as const;
export type Theme = (typeof THEMES)[number];

export const THEME_KEY = "aleogr.theme";
const DARK_QUERY = "(prefers-color-scheme: dark)";

type ThemeState = {
  /** What the operator chose. "system" follows the device. */
  theme: Theme;
  /** What is on screen now. */
  dark: boolean;
  setTheme(theme: Theme): void;
};

const ThemeContext = createContext<ThemeState | null>(null);

function isTheme(value: unknown): value is Theme {
  return THEMES.includes(value as Theme);
}

function remembered(): Theme {
  try {
    const value = window.localStorage.getItem(THEME_KEY);
    return isTheme(value) ? value : "system";
  } catch {
    return "system";
  }
}

function deviceIsDark(): boolean {
  return typeof window.matchMedia === "function" && window.matchMedia(DARK_QUERY).matches;
}

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [theme, setThemeState] = useState<Theme>(remembered);
  const [deviceDark, setDeviceDark] = useState<boolean>(deviceIsDark);

  useEffect(() => {
    if (typeof window.matchMedia !== "function") return;
    const query = window.matchMedia(DARK_QUERY);
    const follow = (event: MediaQueryListEvent) => setDeviceDark(event.matches);
    query.addEventListener("change", follow);
    return () => query.removeEventListener("change", follow);
  }, []);

  const dark = theme === "system" ? deviceDark : theme === "dark";

  useEffect(() => {
    const root = document.documentElement;
    const colors = scheme(dark);
    for (const role of ROLES) root.style.setProperty(cssVariable(role), colors[role]);
    root.style.colorScheme = dark ? "dark" : "light";
    root.dataset.theme = dark ? "dark" : "light";
  }, [dark]);

  const state = useMemo<ThemeState>(
    () => ({
      theme,
      dark,
      setTheme(next) {
        setThemeState(next);
        try {
          window.localStorage.setItem(THEME_KEY, next);
        } catch {
          // The choice still holds for this visit.
        }
      },
    }),
    [theme, dark],
  );

  return <ThemeContext.Provider value={state}>{children}</ThemeContext.Provider>;
}

export function useTheme(): ThemeState {
  const state = useContext(ThemeContext);
  if (!state) throw new Error("useTheme needs a ThemeProvider above it");
  return state;
}
