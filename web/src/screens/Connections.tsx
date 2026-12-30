import { useEffect, useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import "./connections.css";

export const CONNECTIONS_PATH = "/console/connections";
export const CONNECTIONS_API = "/api/connections";

// The order on screen (layout, screen 12). A new vendor is one more name.
const VENDORS = ["github", "gcp", "cloudflare"] as const;
export type Vendor = (typeof VENDORS)[number];
type Status = "connected" | "expired" | "unknown" | "not connected" | "not configured";

export type Connection = {
  family: string;
  vendor: string;
  status: Status;
  account?: string;
  since?: string;
  until?: string;
  reach?: Reach;
  lastError?: { what: string; when: string };
  // The level of a connection that works, and how it goes up: at the
  // vendor (a button here sends the operator there) or at the secret store.
  access?: "read" | "write";
  raise?: "vendor" | "store" | "not configured";
  lowerEndsReading?: boolean;
  write?: { since?: string; until?: string; reach?: Reach };
};

type Reach = { accounts?: string[]; can?: string[]; sees?: string; manage?: string };

export type Session = { doorkeeper?: string; since?: string };

// What the service says when a connection came back from the vendor:
// ?gcp=connected, ?github=cancelled, ?github=raised and so on.
export function backFrom(search: string): { vendor: Vendor; how: "connected" | "raised" | "cancelled" | "failed" } | null {
  const asked = new URLSearchParams(search);
  for (const vendor of VENDORS) {
    const how = asked.get(vendor);
    if (how === "connected" || how === "raised" || how === "cancelled" || how === "failed") return { vendor, how };
  }
  return null;
}

const known = (vendor: string): vendor is Vendor => (VENDORS as readonly string[]).includes(vendor);
const down = (c: Connection) => c.status === "expired" || c.status === "unknown";
// Only an access that was borrowed is started and ended here; the token in
// the secret store is not (decision 6).
const borrowed = (c: Connection) => c.vendor !== "cloudflare";

// One reading of the connections, shared by the frame (for its warning and
// its reading time) and by this screen.
export type Reading = { list: Connection[] | null; failed: boolean; readAt: Date | null; busy: boolean; again(): void };

export function useConnections(): Reading {
  const [list, setList] = useState<Connection[] | null>(null);
  const [readAt, setReadAt] = useState<Date | null>(null);
  const [failed, setFailed] = useState(false);
  const [busy, setBusy] = useState(true);
  const [turn, setTurn] = useState(0);

  useEffect(() => {
    let current = true;
    setBusy(true);
    fetch(CONNECTIONS_API, { credentials: "same-origin" })
      .then((answer) => (answer.ok ? answer.json() : Promise.reject()))
      .then((body: { connections: Connection[] }) => {
        if (!current) return;
        setList(body.connections.filter((c) => known(c.vendor)));
        setReadAt(new Date());
        setFailed(false);
      })
      .catch(() => current && setFailed(true))
      .finally(() => current && setBusy(false));
    return () => {
      current = false;
    };
  }, [turn]);

  return { list, failed, readAt, busy, again: () => setTurn((n) => n + 1) };
}

export function Connections({
  reading,
  search = "",
  session = {},
}: {
  reading: Reading;
  search?: string;
  session?: Session;
}) {
  const { t, language } = useI18n();
  const { list, failed, readAt } = reading;
  const [asking, setAsking] = useState<string | null>(null);
  const [notEnded, setNotEnded] = useState<string | null>(null);
  // Lowering an access that takes the reading with it asks first; the
  // steps for the secret store open in place.
  const [lowering, setLowering] = useState<string | null>(null);
  const [notLowered, setNotLowered] = useState<string | null>(null);
  const [steps, setSteps] = useState<string | null>(null);
  // How a connection came back from the vendor is said once: the address is
  // cleaned, so that reading the page again does not repeat it, and the
  // sentence goes away with the next action on this screen.
  const [back, setBack] = useState(() => backFrom(search));
  useEffect(() => {
    if (back) window.history.replaceState(null, "", window.location.pathname);
  }, []);

  const moment = (value: string | Date) =>
    new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" }).format(new Date(value));
  const name = (vendor: string) => t(`connections.vendor.${vendor}` as TextKey);

  const disconnect = (vendor: string) => {
    setAsking(null);
    setNotEnded(null);
    setBack(null);
    fetch(`${CONNECTIONS_API}/${vendor}/disconnect`, { method: "POST", credentials: "same-origin" })
      .then((answer) => (answer.ok ? undefined : Promise.reject()))
      .catch(() => setNotEnded(vendor))
      .finally(reading.again);
  };

  const lower = (vendor: string) => {
    setLowering(null);
    setNotLowered(null);
    setBack(null);
    fetch(`${CONNECTIONS_API}/${vendor}/lower`, { method: "POST", credentials: "same-origin" })
      .then((answer) => (answer.ok ? answer.json() : Promise.reject()))
      .then((body: { reconnect?: string }) => {
        // The vendor took the reading too: the browser goes to connect again.
        if (body.reconnect?.startsWith(`${CONNECTIONS_API}/`)) window.location.assign(body.reconnect);
        else reading.again();
      })
      .catch(() => {
        setNotLowered(vendor);
        reading.again();
      });
  };

  if (failed && !list) {
    return (
      <main className="connections">
        <h1>{t("connections.title")}</h1>
        <p role="alert">{t("connections.unread")}</p>
        <button type="button" className="connections-button" onClick={reading.again}>
          {t("connections.again")}
        </button>
      </main>
    );
  }
  if (!list) {
    return (
      <main className="connections">
        <h1>{t("connections.title")}</h1>
        <p>{t("connections.reading")}</p>
      </main>
    );
  }

  const connected = list.filter((c) => c.status === "connected").length;
  const writing = list.filter((c) => c.access === "write").length;
  // What is down comes first; the rest keeps the order of the vendors.
  const ordered = [...list].sort(
    (a, b) => Number(down(b)) - Number(down(a)) || VENDORS.indexOf(a.vendor as Vendor) - VENDORS.indexOf(b.vendor as Vendor),
  );
  // Nothing borrowed yet: the token in the secret store does not count,
  // it is there before the operator's first visit.
  const nothingYet = list.filter(borrowed).every((c) => c.status === "not connected");
  const until = (value: string) =>
    value === "with the session"
      ? t("connections.until.session")
      : value === "no end"
        ? t("connections.until.never")
        : moment(value);

  return (
    <main className="connections">
      <h1>{t("connections.title")}</h1>
      <p className="connections-count">
        <span>{t("connections.count", { connected, total: list.length })}</span>{" "}
        <span>{t("connections.count.write", { writing })}</span>
      </p>
      {back && (
        <p className="connections-note" role="status">
          {t(`connections.back.${back.how}`, { vendor: name(back.vendor) })}
        </p>
      )}
      {failed && <p role="alert">{t("connections.unread")}</p>}
      {nothingYet && <p className="connections-note">{t("connections.start")}</p>}

      {ordered.map((c) => {
        const prominent = down(c) || (nothingYet && c.vendor === "github");
        const accounts = c.reach?.accounts ?? [];
        return (
          <section
            key={c.vendor}
            className={"connections-block" + (down(c) ? " connections-down" : "")}
            aria-labelledby={`connection-${c.vendor}`}
          >
            <div className="connections-first">
              <h2 id={`connection-${c.vendor}`}>{name(c.vendor)}</h2>
              <span className={"connections-status connections-status-" + c.status.replace(" ", "-")}>
                {t(`connections.status.${c.status}` as TextKey)}
              </span>
              <span className="connections-space" />
              {borrowed(c) && c.status === "connected" && asking !== c.vendor && (
                <button type="button" className="connections-button" onClick={() => setAsking(c.vendor)}>
                  {t("connections.disconnect")}
                </button>
              )}
              {borrowed(c) && (c.status === "not connected" || down(c)) && (
                <a
                  className={"connections-button" + (prominent ? " connections-prominent" : "")}
                  href={`${CONNECTIONS_API}/${c.vendor}/connect`}
                >
                  {t(down(c) ? "connections.reconnect" : "connections.connect")}
                </a>
              )}
            </div>
            <p className="connections-for">{t(`connections.for.${c.vendor}` as TextKey)}</p>

            {asking === c.vendor && (
              <div className="connections-ask" role="alertdialog" aria-labelledby={`ask-${c.vendor}`}>
                <p id={`ask-${c.vendor}`}>{t("connections.disconnect.ask", { vendor: name(c.vendor) })}</p>
                <button type="button" className="connections-button" onClick={() => disconnect(c.vendor)}>
                  {t("connections.disconnect.yes", { vendor: name(c.vendor) })}
                </button>
                <button type="button" className="connections-button connections-prominent" onClick={() => setAsking(null)}>
                  {t("connections.disconnect.no")}
                </button>
              </div>
            )}
            {notEnded === c.vendor && <p role="alert">{t("connections.disconnect.failed")}</p>}
            {c.status === "not configured" && <p className="connections-note">{t("connections.notSetUp")}</p>}

            {c.lastError && (
              <p className="connections-error">
                <strong>{t("connections.error")}</strong>{" "}
                {t("connections.error.detail", {
                  what: c.lastError.what,
                  when: moment(c.lastError.when),
                  read: moment(readAt ?? new Date()),
                })}
              </p>
            )}

            <dl className="connections-properties">
              {c.account && (
                <>
                  <dt>{t("connections.account")}</dt>
                  <dd>{c.account}</dd>
                </>
              )}
              {accounts.length > 0 && !(accounts.length === 1 && accounts[0] === c.account) && (
                <>
                  <dt>{t("connections.accounts")}</dt>
                  <dd>{accounts.join(", ")}</dd>
                </>
              )}
              <dt>{t("connections.kept")}</dt>
              <dd>{t(borrowed(c) ? "connections.kept.borrowed" : "connections.kept.vault")}</dd>
              {c.since && (
                <>
                  <dt>{t("connections.since")}</dt>
                  <dd>{moment(c.since)}</dd>
                </>
              )}
              {c.until && (
                <>
                  <dt>{t("connections.until")}</dt>
                  <dd>{until(c.until)}</dd>
                </>
              )}
            </dl>

            {c.access && (
              <div className={"connections-access" + (c.access === "write" ? " connections-access-write" : "")}>
                <p className="connections-levels" aria-label={t(`connections.access.${c.access}.is`)}>
                  <span className={c.access === "read" ? "connections-level-now" : ""} aria-hidden="true">
                    {t("connections.access.read")}
                  </span>
                  <span className={c.access === "write" ? "connections-level-now" : ""} aria-hidden="true">
                    {t("connections.access.write")}
                  </span>
                </p>
                <p className="connections-access-says">
                  {c.access === "read"
                    ? t(borrowed(c) ? "connections.access.read.says" : "connections.access.read.says.vault")
                    : t(borrowed(c) ? "connections.access.write.says" : "connections.access.write.says.vault", {
                        since: c.write?.since ? moment(c.write.since) : t("connections.access.since.unknown"),
                        until: c.write?.until ? until(c.write.until) : t("connections.until.never"),
                      })}
                </p>
                {c.raise === "vendor" && c.access === "read" && (
                  <a className="connections-button" href={`${CONNECTIONS_API}/${c.vendor}/raise`}>
                    {t("connections.raise")}
                  </a>
                )}
                {borrowed(c) && c.access === "write" && lowering !== c.vendor && (
                  <button
                    type="button"
                    className="connections-button"
                    onClick={() => (c.lowerEndsReading ? setLowering(c.vendor) : lower(c.vendor))}
                  >
                    {t("connections.lower")}
                  </button>
                )}
                {c.raise === "store" && (
                  <button
                    type="button"
                    className="connections-button"
                    aria-expanded={steps === c.vendor}
                    onClick={() => setSteps(steps === c.vendor ? null : c.vendor)}
                  >
                    {t(c.access === "write" ? "connections.token.remove" : "connections.token.add")}
                  </button>
                )}
              </div>
            )}
            {c.access === "read" && c.raise === "not configured" && (
              <p className="connections-note">{t("connections.raise.notSetUp")}</p>
            )}
            {lowering === c.vendor && (
              <div className="connections-ask" role="alertdialog" aria-labelledby={`lower-${c.vendor}`}>
                <p id={`lower-${c.vendor}`}>{t("connections.lower.ask", { vendor: name(c.vendor) })}</p>
                <button type="button" className="connections-button" onClick={() => lower(c.vendor)}>
                  {t("connections.lower.yes")}
                </button>
                <button type="button" className="connections-button connections-prominent" onClick={() => setLowering(null)}>
                  {t("connections.lower.no")}
                </button>
              </div>
            )}
            {notLowered === c.vendor && <p role="alert">{t("connections.lower.failed")}</p>}
            {steps === c.vendor && c.raise === "store" && (
              <div className="connections-steps">
                <p>{t(c.access === "write" ? "connections.token.remove.why" : "connections.token.add.why")}</p>
                <ol>
                  {(c.access === "write" ? (["1", "2"] as const) : (["1", "2", "3"] as const)).map((n) => (
                    <li key={n}>
                      {t(`connections.token.${c.access === "write" ? "remove" : "add"}.${n}` as TextKey)}
                    </li>
                  ))}
                </ol>
              </div>
            )}

            {c.reach && (
              <div className="connections-columns">
                <div className="connections-can">
                  <h3>{t("connections.can")}</h3>
                  {(c.reach.can ?? []).length > 0 ? (
                    <ul>
                      {(c.reach.can ?? []).map((permission) => (
                        <li key={permission}>{permission}</li>
                      ))}
                    </ul>
                  ) : (
                    <p>{t("connections.can.none")}</p>
                  )}
                  {c.reach.sees && <p>{c.reach.sees}</p>}
                </div>
                {c.access && (
                  <div className="connections-can">
                    <h3>{t("connections.can.write")}</h3>
                    {!c.write?.reach ? (
                      <p>{t("connections.can.write.none")}</p>
                    ) : (c.write.reach.can ?? []).length > 0 ? (
                      <ul>
                        {(c.write.reach.can ?? []).map((permission) => (
                          <li key={permission}>{permission}</li>
                        ))}
                      </ul>
                    ) : (
                      <p>{t("connections.can.none")}</p>
                    )}
                    {c.write?.reach?.sees && <p>{c.write.reach.sees}</p>}
                    {c.write?.reach?.manage && /^https:\/\//.test(c.write.reach.manage) && borrowed(c) && (
                      <p>
                        <a href={c.write.reach.manage} target="_blank" rel="noreferrer">
                          {t("connections.manage.write", { vendor: name(c.vendor) })}
                        </a>
                      </p>
                    )}
                  </div>
                )}
              </div>
            )}
            {!borrowed(c) && <p className="connections-note">{t("connections.vault.change")}</p>}
            {c.reach?.manage && /^https:\/\//.test(c.reach.manage) && (
              <p>
                <a href={c.reach.manage} target="_blank" rel="noreferrer">
                  {t("connections.manage", { vendor: name(c.vendor) })}
                </a>
              </p>
            )}
          </section>
        );
      })}

      <section className="connections-signed" aria-labelledby="connections-signed">
        <h2 id="connections-signed">{t("connections.signedIn")}</h2>
        <dl className="connections-properties">
          <dt>{t("connections.account")}</dt>
          <dd>{t("connections.signedIn.who")}</dd>
          {session.doorkeeper === "google" && (
            <>
              <dt>{t("connections.signedIn.through")}</dt>
              <dd>{t("connections.signedIn.google")}</dd>
            </>
          )}
          {session.since && (
            <>
              <dt>{t("connections.since")}</dt>
              <dd>{moment(session.since)}</dd>
            </>
          )}
        </dl>
        <p className="connections-note">{t("connections.signedIn.note")}</p>
      </section>
    </main>
  );
}
