import { useEffect, useState } from "react";
import { useI18n, type TextKey } from "./i18n/I18nProvider";
import { THEMES, useTheme, type Theme } from "./theme/ThemeProvider";

type Health = "asking" | "answering" | "silent";

const HEALTH_TEXT: Record<Health, TextKey> = {
  asking: "health.asking",
  answering: "health.answering",
  silent: "health.silent",
};

const THEME_TEXT: Record<Theme, TextKey> = {
  system: "theme.system",
  light: "theme.light",
  dark: "theme.dark",
};

// Still a skeleton: it proves the service answers, the themes switch and the
// texts come from the translation file. The real screens replace it.
export function App() {
  const { t } = useI18n();
  const { theme, setTheme } = useTheme();
  const [health, setHealth] = useState<Health>("asking");

  useEffect(() => {
    let alive = true;
    fetch("/api/health")
      .then((r) => (r.ok ? r.json() : Promise.reject(new Error(String(r.status)))))
      .then((body: { status?: string }) => {
        if (alive) setHealth(body.status === "ok" ? "answering" : "silent");
      })
      .catch(() => {
        if (alive) setHealth("silent");
      });
    return () => {
      alive = false;
    };
  }, []);

  return (
    <main style={{ padding: 24, display: "grid", gap: 16, maxWidth: 560 }}>
      <h1 style={{ margin: 0, fontSize: 28, fontWeight: 400 }}>{t("app.name")}</h1>
      <p style={{ margin: 0 }}>
        <span style={{ color: "var(--md-on-surface-variant)" }}>{t("health.label")}</span>{" "}
        <span data-testid="health" data-health={health}>
          {t(HEALTH_TEXT[health])}
        </span>
      </p>
      <fieldset
        style={{
          margin: 0,
          padding: "4px 0",
          border: 0,
          borderRadius: 12,
          background: "var(--md-surface-container-low)",
        }}
      >
        <legend style={{ padding: "0 16px", fontSize: 14, fontWeight: 500 }}>
          {t("theme.label")}
        </legend>
        {THEMES.map((option) => (
          <label
            key={option}
            style={{ display: "flex", alignItems: "center", gap: 12, minHeight: 48, padding: "0 16px" }}
          >
            <input
              type="radio"
              name="theme"
              value={option}
              checked={theme === option}
              onChange={() => setTheme(option)}
              style={{ accentColor: "var(--md-primary)", width: 20, height: 20 }}
            />
            <span>
              {t(THEME_TEXT[option])}
              {option === "system" && (
                <span
                  style={{ display: "block", fontSize: 13, color: "var(--md-on-surface-variant)" }}
                >
                  {t("theme.system.hint")}
                </span>
              )}
            </span>
          </label>
        ))}
      </fieldset>
    </main>
  );
}
