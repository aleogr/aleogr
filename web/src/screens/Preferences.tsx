import { useId } from "react";
import { LANGUAGES, useI18n, type Language, type TextKey } from "../i18n/I18nProvider";
import { THEMES, useTheme, type Theme } from "../theme/ThemeProvider";
import "./preferences.css";

const THEME_TEXT: Record<Theme, TextKey> = {
  system: "theme.system",
  light: "theme.light",
  dark: "theme.dark",
};

const LANGUAGE_TEXT: Record<Language, TextKey> = {
  en: "language.en",
};

// The Preferences page (layout, screen 13): theme, language and sign out.
// A choice takes effect at once; there is no save button.
export function Preferences({ onSignOut }: { onSignOut: () => void }) {
  const { t, language, setLanguage } = useI18n();
  const { theme, setTheme } = useTheme();
  const id = useId();

  return (
    <main className="preferences">
      <h1>{t("preferences.title")}</h1>

      <section role="radiogroup" aria-labelledby={`${id}-theme`}>
        <h2 id={`${id}-theme`}>{t("preferences.theme")}</h2>
        {THEMES.map((option) => (
          <label key={option} className="preferences-option">
            <input
              type="radio"
              name={`${id}-theme`}
              checked={theme === option}
              onChange={() => setTheme(option)}
            />
            <span>{t(THEME_TEXT[option])}</span>
            {option === "system" && (
              <span className="preferences-hint">{t("theme.system.hint")}</span>
            )}
          </label>
        ))}
      </section>

      <section role="radiogroup" aria-labelledby={`${id}-language`}>
        <h2 id={`${id}-language`}>{t("preferences.language")}</h2>
        {(Object.keys(LANGUAGES) as Language[]).map((option) => (
          <label key={option} className="preferences-option">
            <input
              type="radio"
              name={`${id}-language`}
              checked={language === option}
              onChange={() => setLanguage(option)}
            />
            <span lang={option}>{t(LANGUAGE_TEXT[option])}</span>
          </label>
        ))}
      </section>

      <p className="preferences-note">{t("preferences.kept")}</p>

      <section className="preferences-leave">
        <button type="button" className="preferences-signout" onClick={onSignOut}>
          {t("signout")}
        </button>
        <p className="preferences-note">{t("preferences.signout.detail")}</p>
      </section>
    </main>
  );
}
