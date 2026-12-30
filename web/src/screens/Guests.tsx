import { useEffect, useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { CONNECTIONS_PATH } from "./Connections";
import { MAIL } from "./Initialize";
import { ask, type Read } from "./readings";
import { Tip } from "./Tasks";
import "./newproject.css";
import "./guests.css";

// The guest list of an environment, as the service answers it
// (docs/layout.md, "Guests"). An e-mail here is someone's personal data:
// it lives on this screen only, never in the address nor in the browser.
export const GUESTS_API = "/api/guests";
export type GuestsAnswer = {
  guests: { email: string; lastSignIn?: string }[];
  others: number;
  signIns: boolean;
  used: number;
  seats: number;
};

export const guestsApi = (project: string, environment: string) =>
  `${GUESTS_API}?project=${encodeURIComponent(project)}&environment=${encodeURIComponent(environment)}`;

type Adding = { email: string; busy: boolean; failed: TextKey | null };

export function Guests({ project, environment, address, turn }: { project: string; environment: string; address: string; turn: number }) {
  const { t, language } = useI18n();
  const url = guestsApi(project, environment);
  const [list, setList] = useState<Read<GuestsAnswer>>({ state: "reading" });
  const [adding, setAdding] = useState<Adding | null>(null);
  const [added, setAdded] = useState("");
  useEffect(() => {
    let current = true;
    setList({ state: "reading" });
    setAdded("");
    ask<GuestsAnswer>(url).then((r) => current && setList(r));
    return () => {
      current = false;
    };
  }, [url, turn]);

  const add = (email: string) => {
    if (!MAIL.test(email)) return setAdding({ email, busy: false, failed: "initialize.guest.wrong" });
    setAdding({ email, busy: true, failed: null });
    fetch(GUESTS_API, {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ project, environment, email }),
    })
      .then((answer) => {
        if (!answer.ok) throw new Error();
        return answer.json() as Promise<GuestsAnswer>;
      })
      .then((answer) => {
        setList({ state: "read", answer });
        setAdding(null);
        setAdded(email);
      })
      .catch(() => setAdding({ email, busy: false, failed: "guests.failed" }));
  };

  const when = (value: string) => new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" }).format(new Date(value));
  const read = list.state === "read" ? list.answer : null;

  return (
    <section aria-labelledby="environment-guests" className="guests">
      <div className="guests-heading">
        <h2 id="environment-guests">{t("guests")}</h2>
        <Tip text={t("guests.tip")} />
        {read?.signIns && <span className="guests-seats">{t("guests.seats", { used: read.used, seats: read.seats })}</span>}
      </div>

      {list.state === "reading" && <p className="environment-note">{t("overview.reading")}</p>}
      {list.state !== "reading" && list.state !== "read" && (
        <p className="environment-note" role="alert">
          {t("guests.unread")} {t(`overview.unread.${list.state}` as TextKey, { vendor: t("connections.vendor.cloudflare") })}
          {(list.state === "not connected" || list.state === "expired") && (
            <>
              {" "}
              <a href={CONNECTIONS_PATH}>{t("frame.warning.link")}</a>
            </>
          )}
        </p>
      )}

      {read && (
        <>
          {read.guests.length > 0 && (
            <ul className="guests-list" aria-label={t("guests")}>
              {read.guests.map((g) => (
                <li key={g.email}>
                  <span className="guests-who">{g.email}</span>
                  {read.signIns && (
                    <span className="environment-small">
                      {g.lastSignIn ? t("guests.last", { when: when(g.lastSignIn) }) : t("guests.last.never")}
                    </span>
                  )}
                </li>
              ))}
            </ul>
          )}
          {!read.signIns && <p className="environment-note guests-note">{t("guests.last.unread")}</p>}
          {read.others > 0 && <p className="environment-note guests-note">{t("guests.others", { count: read.others })}</p>}

          {adding ? (
            <form
              className="guests-form"
              noValidate
              onSubmit={(e) => {
                e.preventDefault();
                add(adding.email.trim());
              }}
            >
              <label htmlFor="guests-email">{t("guests.email")}</label>
              <input
                id="guests-email"
                type="text"
                inputMode="email"
                autoComplete="off"
                autoFocus
                spellCheck={false}
                placeholder={t("initialize.guest.example")}
                value={adding.email}
                disabled={adding.busy}
                aria-invalid={adding.failed === "initialize.guest.wrong"}
                aria-describedby="guests-about"
                onChange={(e) => setAdding({ email: e.target.value, busy: false, failed: null })}
              />
              {adding.failed && (
                <p className="guests-failed" role="alert">
                  {t(adding.failed)}
                </p>
              )}
              <p id="guests-about">{t("guests.about", { address, seats: read.seats })}</p>
              <div className="automation-actions">
                <button type="submit" className="automation-button" disabled={adding.busy || adding.email.trim() === ""}>
                  {t(adding.busy ? "guests.adding" : "guests.add.do")}
                </button>
                <button type="button" className="automation-button automation-tonal" disabled={adding.busy} onClick={() => setAdding(null)}>
                  {t("guests.cancel")}
                </button>
              </div>
            </form>
          ) : (
            <button
              type="button"
              className="new-dashed guests-add"
              onClick={() => {
                setAdded("");
                setAdding({ email: "", busy: false, failed: null });
              }}
            >
              <span aria-hidden="true">{t("new.plus")}</span> {t("guests.add")}
            </button>
          )}
          <p className="environment-note" role="status">
            {added && t("guests.added", { email: added, address })}
          </p>
        </>
      )}
    </section>
  );
}
