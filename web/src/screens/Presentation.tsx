import { useEffect, useId, useRef, useState } from "react";
import { GoogleButton } from "../components/GoogleButton";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { THEMES, useTheme, type Theme } from "../theme/ThemeProvider";
import "./presentation.css";

export const SIGN_IN_PATH = "/api/auth/login";
export const SOURCE_URL = "https://github.com/aleogr/aleogr";

// Why the visitor is back here without getting in. The service says it in
// the address when it sends the visitor back: /?signin=refused.
export const REFUSALS = ["refused", "failed", "ended"] as const;
export type Refusal = (typeof REFUSALS)[number];

export function refusalFrom(search: string): Refusal | null {
  const value = new URLSearchParams(search).get("signin");
  return REFUSALS.includes(value as Refusal) ? (value as Refusal) : null;
}

// Where in the console to go back to after signing in. The service puts it
// in the address when it sends the visitor here from a console page.
export function nextFrom(search: string): string | null {
  const value = new URLSearchParams(search).get("next");
  return value === "/console" || value?.startsWith("/console/") ? value : null;
}

export function signInPath(next: string | null): string {
  return next ? `${SIGN_IN_PATH}?next=${encodeURIComponent(next)}` : SIGN_IN_PATH;
}

const THEME_TEXT: Record<Theme, TextKey> = {
  system: "theme.system",
  light: "theme.light",
  dark: "theme.dark",
};

// The public page at the root (layout, screens 1 and 2). Discreet: it shows
// no data and invites nobody in.
export function Presentation({
  refusal = null,
  next = null,
}: {
  refusal?: Refusal | null;
  next?: string | null;
}) {
  const { t } = useI18n();
  const { theme, setTheme } = useTheme();
  const [open, setOpen] = useState(refusal !== null);
  const menuId = useId();
  const corner = useRef<HTMLDivElement>(null);
  const opener = useRef<HTMLButtonElement>(null);
  const menu = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    menu.current?.querySelector<HTMLElement>("a")?.focus();
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      setOpen(false);
      opener.current?.focus();
    };
    const onPointer = (event: PointerEvent) => {
      if (!corner.current?.contains(event.target as Node)) setOpen(false);
    };
    document.addEventListener("keydown", onKey);
    document.addEventListener("pointerdown", onPointer);
    return () => {
      document.removeEventListener("keydown", onKey);
      document.removeEventListener("pointerdown", onPointer);
    };
  }, [open]);

  const nextTheme = THEMES[(THEMES.indexOf(theme) + 1) % THEMES.length];

  return (
    <div className="presentation">
      <header className="presentation-top">
        <span className="presentation-brand">
          <span className="presentation-mark" aria-hidden="true">
            {t("app.name").charAt(0)}
          </span>
          <span className="presentation-name">{t("app.name")}</span>
          <span className="presentation-kind">{t("app.kind")}</span>
        </span>
        <div className="presentation-corner" ref={corner}>
          <button
            type="button"
            className="presentation-signin"
            ref={opener}
            aria-haspopup="dialog"
            aria-expanded={open}
            aria-controls={menuId}
            onClick={() => setOpen((was) => !was)}
          >
            {t("signin.open")}
          </button>
          <button
            type="button"
            className="presentation-theme"
            aria-label={t("theme.change", { theme: t(THEME_TEXT[theme]) })}
            onClick={() => setTheme(nextTheme)}
          >
            <svg aria-hidden="true" width="24" height="24" viewBox="0 0 24 24">
              <circle cx="12" cy="12" r="8" fill="none" stroke="currentColor" strokeWidth="1.8" />
              <path d="M12 4v16a8 8 0 0 0 0-16z" fill="currentColor" />
            </svg>
          </button>
          {open && (
            <div
              id={menuId}
              ref={menu}
              className="presentation-menu"
              role="dialog"
              aria-label={t("signin.menu")}
            >
              {refusal ? (
                <div role="alert" className="presentation-message">
                  <span className="presentation-message-title">
                    {t(`signin.${refusal}.title`)}
                  </span>
                  <span className="presentation-note">{t(`signin.${refusal}.detail`)}</span>
                </div>
              ) : (
                <span className="presentation-note">{t("signin.operatorOnly")}</span>
              )}
              <GoogleButton
                href={signInPath(next)}
                text={refusal ? t(`signin.${refusal}.action`) : t("signin.google")}
              />
            </div>
          )}
        </div>
      </header>
      <main className="presentation-center">
        <p>{t("presentation.sentence")}</p>
      </main>
      <footer className="presentation-foot">
        <a href={SOURCE_URL}>{t("presentation.source")}</a>
      </footer>
    </div>
  );
}
