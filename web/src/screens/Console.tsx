import { useEffect, useState } from "react";
import { useI18n } from "../i18n/I18nProvider";
import { Preferences } from "./Preferences";
import "./presentation.css";
import "./console.css";

export const SESSION_PATH = "/api/session";
export const SIGN_OUT_PATH = "/api/auth/logout";
export const PREFERENCES_PATH = "/console/preferences";

// Where the browser goes when the session is not there any more: the
// presentation, which says why and remembers the way back.
export function endedPath(path: string): string {
  return `/?signin=ended&next=${encodeURIComponent(path)}`;
}

// The console, for now its door and the Preferences page: it shows nothing
// before the service confirms the session. The frame and the other screens
// arrive with the next steps.
export function Console({
  path,
  leave = (to) => window.location.replace(to),
}: {
  path: string;
  leave?: (to: string) => void;
}) {
  const { t } = useI18n();
  const [signedIn, setSignedIn] = useState(false);

  useEffect(() => {
    let current = true;
    fetch(SESSION_PATH, { credentials: "same-origin" })
      .then((answer) => {
        if (!current) return;
        if (answer.ok) setSignedIn(true);
        else leave(endedPath(path));
      })
      .catch(() => current && leave(endedPath(path)));
    return () => {
      current = false;
    };
    // The check runs once, when the console opens.
  }, []);

  if (!signedIn) return null;

  const signOut = () => {
    fetch(SIGN_OUT_PATH, { method: "POST", credentials: "same-origin" }).finally(() => leave("/"));
  };
  const onPreferences = path === PREFERENCES_PATH;

  return (
    <div className="presentation">
      <header className="presentation-top">
        <a className="presentation-brand console-home" href="/console">
          <span className="presentation-mark" aria-hidden="true">
            {t("app.name").charAt(0)}
          </span>
          <span className="presentation-name">{t("app.name")}</span>
          <span className="presentation-kind">{t("app.kind")}</span>
        </a>
        {!onPreferences && (
          <a className="presentation-signin console-link" href={PREFERENCES_PATH}>
            {t("preferences.title")}
          </a>
        )}
      </header>
      {onPreferences ? (
        <Preferences onSignOut={signOut} />
      ) : (
        <main className="presentation-center">
          <p>{t("console.arriving")}</p>
        </main>
      )}
    </div>
  );
}
