import { useEffect, useRef, useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { CONNECTIONS_PATH } from "./Connections";
import { MAIL } from "./Initialize";
import { environmentPath } from "./Overview";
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
  // On the list of a tenant: how many guests its environment has.
  environment?: number;
  // What could not be done for the guest just taken off the list.
  left?: ("erase" | "sign out" | "seat")[];
};

export const guestsApi = (project: string, environment: string, tenant = "") =>
  `${GUESTS_API}?project=${encodeURIComponent(project)}&environment=${encodeURIComponent(environment)}${tenant ? `&tenant=${encodeURIComponent(tenant)}` : ""}`;
// Only what the service said: the words of the browser say nothing here.
const whyOf = (e: unknown) => (e instanceof Error && e.cause === "said" ? e.message : undefined);
// The part "Guests" of the Environment screen, for a link that leads to it.
const PART = "environment-guests";

const LEFT = { erase: "guests.left.erase", "sign out": "guests.left.signOut", seat: "guests.left.seat" } as const;

// What the service said of a call that failed, or nothing.
type Why = { why?: string };
type Removing = { email: string; busy: boolean; failed: boolean } & Why;
type Removed = { email: string; left: NonNullable<GuestsAnswer["left"]>; busy: boolean };
type Adding = { email: string; busy: boolean; failed: TextKey | null } & Why;

// Of an environment, or of one of its tenants when one is named. tenants:
// the environment has addresses of tenants, which its guests open too.
export function Guests({
  project,
  environment,
  tenant,
  tenants = false,
  address,
  turn,
}: {
  project: string;
  environment: string;
  tenant?: string;
  tenants?: boolean;
  address: string;
  turn: number;
}) {
  const { t, language } = useI18n();
  const url = guestsApi(project, environment, tenant);
  const [list, setList] = useState<Read<GuestsAnswer>>({ state: "reading" });
  const [adding, setAdding] = useState<Adding | null>(null);
  const [added, setAdded] = useState("");
  const [removing, setRemoving] = useState<Removing | null>(null);
  const [removed, setRemoved] = useState<Removed | null>(null);
  useEffect(() => {
    let current = true;
    setList({ state: "reading" });
    setAdded("");
    setRemoving(null);
    setRemoved(null);
    ask<GuestsAnswer>(url).then((r) => current && setList(r));
    return () => {
      current = false;
    };
  }, [url, turn]);

  // Led here by a link: the list is read after the page is in place.
  const heading = useRef<HTMLHeadingElement>(null);
  const isRead = list.state === "read";
  useEffect(() => {
    if (isRead && window.location.hash === `#${PART}`) heading.current?.scrollIntoView?.();
  }, [isRead]);

  const send = (to: string, email: string): Promise<GuestsAnswer> =>
    fetch(to, {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ project, environment, tenant, email }),
    }).then(async (answer) => {
      if (!answer.ok) throw new Error(((await answer.json().catch(() => ({}))) as { detail?: string }).detail, { cause: "said" });
      return answer.json() as Promise<GuestsAnswer>;
    });

  // Asked again, the service does only what is missing.
  const remove = (email: string) => {
    setRemoving({ email, busy: true, failed: false });
    send(`${GUESTS_API}/remove`, email)
      .then((answer) => {
        setList({ state: "read", answer });
        setRemoving(null);
        setRemoved({ email, left: answer.left ?? [], busy: false });
      })
      .catch((e) => setRemoving({ email, busy: false, failed: true, why: whyOf(e) }));
  };
  const finish = (was: Removed) => {
    setRemoved({ ...was, busy: true });
    send(`${GUESTS_API}/remove`, was.email)
      .then((answer) => {
        setList({ state: "read", answer });
        setRemoved({ email: was.email, left: answer.left ?? [], busy: false });
      })
      .catch(() => setRemoved({ ...was, busy: false }));
  };

  const add = (email: string) => {
    if (!MAIL.test(email)) return setAdding({ email, busy: false, failed: "initialize.guest.wrong" });
    setAdding({ email, busy: true, failed: null });
    send(GUESTS_API, email)
      .then((answer) => {
        setList({ state: "read", answer });
        setAdding(null);
        setAdded(email);
      })
      .catch((e) => setAdding({ email, busy: false, failed: "guests.failed", why: whyOf(e) }));
  };

  const when = (value: string) => new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" }).format(new Date(value));
  const read = list.state === "read" ? list.answer : null;

  return (
    <section aria-labelledby={PART} className="guests">
      <div className="guests-heading">
        <h2 id={PART} ref={heading}>
          {t(tenant ? "guests.tenant" : "guests")}
        </h2>
        <Tip text={tenant ? t("guests.tenant.tip", { name: tenant }) : t("guests.tip")} />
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
                  <button
                    type="button"
                    className="guests-remove"
                    aria-label={t("guests.remove.whom", { email: g.email })}
                    aria-expanded={removing?.email === g.email}
                    disabled={!!removing?.busy}
                    onClick={() => {
                      setAdded("");
                      setRemoved(null);
                      setRemoving({ email: g.email, busy: false, failed: false });
                    }}
                  >
                    {t("guests.remove")}
                  </button>
                  {removing?.email === g.email && (
                    <div className="guests-confirm" role="group" aria-label={t("guests.remove.confirm", { email: g.email })}>
                      <p>
                        <strong>{t("guests.remove.confirm", { email: g.email })}</strong> {t(tenant ? "guests.tenant.remove.about" : "guests.remove.about", { address, environment })}
                      </p>
                      {removing.failed && (
                        <p className="guests-failed" role="alert">
                          {t("guests.remove.failed")}
                          {removing.why && ` ${t("guests.why", { why: removing.why })}`}
                        </p>
                      )}
                      <div className="automation-actions">
                        <button type="button" className="automation-button" disabled={removing.busy} onClick={() => remove(g.email)}>
                          {t(removing.busy ? "guests.removing" : "guests.remove.yes")}
                        </button>
                        <button type="button" className="automation-button automation-tonal" disabled={removing.busy} onClick={() => setRemoving(null)}>
                          {t("guests.cancel")}
                        </button>
                      </div>
                    </div>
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
                  {adding.why && ` ${t("guests.why", { why: adding.why })}`}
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
                setRemoved(null);
                setAdding({ email: "", busy: false, failed: null });
              }}
            >
              <span aria-hidden="true">{t("new.plus")}</span> {t(tenant && read.guests.length === 0 ? "guests.tenant.add.first" : "guests.add")}
            </button>
          )}
          {tenant && (
            <p className="environment-note guests-note">
              {t(read.environment ? "guests.tenant.environment" : "guests.tenant.environment.none", { environment, count: read.environment ?? 0 })}{" "}
              <a href={`${environmentPath(project, environment)}#${PART}`}>{t("guests.tenant.environment.link", { environment })}</a>
            </p>
          )}
          <p className="environment-note" role="status">
            {added && t(tenants ? "guests.added.tenants" : "guests.added", { email: added, address })}
            {removed && t("guests.removed", { email: removed.email })}
          </p>
          {removed && removed.left.length > 0 && (
            <div className="guests-left" role="alert">
              <p>{t("guests.left")}</p>
              <ul>
                {removed.left.map((what) => (
                  <li key={what}>{t(LEFT[what])}</li>
                ))}
              </ul>
              <button type="button" className="automation-button automation-tonal" disabled={removed.busy} onClick={() => finish(removed)}>
                {t(removed.busy ? "guests.removing" : "guests.left.again")}
              </button>
            </div>
          )}
        </>
      )}
    </section>
  );
}
