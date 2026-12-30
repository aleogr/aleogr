import { useEffect, useState } from "react";
import { useI18n } from "../i18n/I18nProvider";
import { CONNECTIONS_PATH } from "./Connections";
import "./costs.css";

export const COSTS_PATH = "/console/costs";
export const COSTS_API = "/api/cloud/costs";
const PLATFORM_PATH = "/console/platform";
const NOT_MANAGED_PATH = "/console/not-managed";

// An amount in one currency, in millionths, as the service answers it.
export type Money = { currency: string; gross: number; credits: number; net: number };
type BoxCost = { box: string; name?: string; costs: Money[] };
type EnvironmentCost = BoxCost & { name: string };
type ProjectCost = { name: string; environments: EnvironmentCost[]; total: Money[] };

export type CostsAnswer = {
  able: boolean;
  from?: string;
  to?: string;
  // The time zone in which the month starts and ends: the vendor's.
  zone?: string;
  countedUntil?: string;
  // Up to when the vendor has counted, in any month.
  lastCounted?: string;
  projects?: ProjectCost[];
  platform?: BoxCost[];
  mislabelled?: BoxCost[];
  notManaged?: BoxCost[];
  other?: BoxCost[];
  total?: Money[];
};

// The month asked for in the address (?month=2026-10), or none: the current one.
export function monthAsked(search: string): string | null {
  const asked = new URLSearchParams(search).get("month");
  return asked && /^\d{4}-(0[1-9]|1[0-2])$/.test(asked) ? asked : null;
}

// "2026-10" moved by a number of months.
export function monthMoved(month: string, by: number): string {
  const [year, number] = month.split("-").map(Number);
  return new Date(Date.UTC(year, number - 1 + by, 1)).toISOString().slice(0, 7);
}

// Amounts added up, each currency apart.
export function added(lists: Money[][]): Money[] {
  const sums = new Map<string, Money>();
  for (const list of lists) {
    for (const m of list) {
      const sum = sums.get(m.currency) ?? { currency: m.currency, gross: 0, credits: 0, net: 0 };
      sums.set(m.currency, {
        currency: m.currency,
        gross: sum.gross + m.gross,
        credits: sum.credits + m.credits,
        net: sum.net + m.net,
      });
    }
  }
  return [...sums.values()].sort((a, b) => a.currency.localeCompare(b.currency));
}

// An amount as it is written: rounded to cents, and never "-0.00".
export function amountWritten(language: string, millionths: number, currency: string): string {
  return new Intl.NumberFormat(language, { style: "currency", currency }).format(Math.round(millionths / 10000) / 100 + 0);
}

// One line of a table: a name and what it spent in each of the two months.
type Line = { key: string; name: string; to?: string; note?: string; now: Money[]; before: Money[] };

// The lines of one part, from the two months read. A line of only one of
// the months still shows, with nothing in the other.
function lines(now: BoxCost[], before: BoxCost[], describe: (b: BoxCost) => Pick<Line, "name" | "to" | "note">): Line[] {
  const all = new Map<string, Line>();
  for (const b of now) all.set(b.box, { key: b.box, ...describe(b), now: b.costs, before: [] });
  for (const b of before) {
    const line = all.get(b.box);
    if (line) line.before = b.costs;
    else all.set(b.box, { key: b.box, ...describe(b), now: [], before: b.costs });
  }
  return [...all.values()];
}

type Read =
  | { state: "reading" }
  | { state: "failed" }
  | { state: "not connected" }
  | { state: "expired" }
  | { state: "refused" }
  | { state: "unable" }
  | { state: "read"; now: CostsAnswer; before: CostsAnswer };

// Why the service would not read: the connection is missing or expired
// (409, told apart by what it says), or the account may not read (403).
type Stopped = "not connected" | "expired" | "refused";

function ask(month: string | null): Promise<CostsAnswer | Stopped> {
  return fetch(COSTS_API + (month ? `?month=${month}` : ""), { credentials: "same-origin" }).then((answer) => {
    if (answer.status === 403) return "refused";
    if (answer.status === 409) {
      return Promise.resolve()
        .then(() => answer.json())
        .then((said: { error?: string }): Stopped => (said.error === "expired" ? "expired" : "not connected"))
        .catch((): Stopped => "not connected");
    }
    return answer.ok ? (answer.json() as Promise<CostsAnswer>) : Promise.reject();
  });
}

export function Costs({ search = "", turn = 0, today = new Date() }: { search?: string; turn?: number; today?: Date }) {
  const { t, language } = useI18n();
  const asked = monthAsked(search);
  const [read, setRead] = useState<Read>({ state: "reading" });
  const [again, setAgain] = useState(0);

  useEffect(() => {
    let current = true;
    setRead({ state: "reading" });
    ask(asked)
      .then((now) => {
        if (typeof now === "string") return current && setRead({ state: now });
        if (!now.able || !now.from) return current && setRead({ state: "unable" });
        // The month before the one read, for the second column.
        return ask(monthMoved(now.from.slice(0, 7), -1)).then((before) => {
          if (!current) return;
          if (typeof before === "string") return setRead({ state: before });
          setRead({ state: "read", now, before });
        });
      })
      .catch(() => current && setRead({ state: "failed" }));
    return () => {
      current = false;
    };
  }, [asked, turn, again]);

  if (read.state !== "read") {
    return (
      <main className="costs">
        <h1>{t("costs.title")}</h1>
        {read.state === "reading" && <p>{t("costs.reading")}</p>}
        {read.state === "unable" && <p>{t("costs.unable")}</p>}
        {(read.state === "not connected" || read.state === "expired") && (
          <p role="alert">
            {t(read.state === "expired" ? "costs.expired" : "costs.notConnected")}{" "}
            <a href={CONNECTIONS_PATH}>{t("frame.warning.link")}</a>
          </p>
        )}
        {read.state === "refused" && <p role="alert">{t("costs.refused")}</p>}
        {read.state === "failed" && (
          <>
            <p role="alert">{t("costs.unread")}</p>
            <button type="button" className="costs-button" onClick={() => setAgain((n) => n + 1)}>
              {t("costs.again")}
            </button>
          </>
        )}
      </main>
    );
  }

  const { now, before } = read;
  const month = (now.from ?? "").slice(0, 7);
  const thisMonth = today.toISOString().slice(0, 7);
  const current = month >= thisMonth;
  const monthName = (m: string) =>
    new Intl.DateTimeFormat(language, { month: "long", year: "numeric", timeZone: "UTC" }).format(new Date(`${m}-01T00:00:00Z`));
  const moment = (value: string) =>
    new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" }).format(new Date(value));

  // Zero is written in the currency of the account: the one the vendor
  // answered in either month.
  const currencies = [...new Set([...(now.total ?? []), ...(before.total ?? [])].map((m) => m.currency))].sort();
  const amount = (millionths: number, currency: string) => amountWritten(language, millionths, currency);
  const written = (list: Money[], pick: (m: Money) => number) => {
    if (list.length > 0) return list.map((m) => amount(pick(m), m.currency)).join(" + ");
    return currencies.length > 0 ? currencies.map((c) => amount(0, c)).join(" + ") : t("costs.nothing");
  };
  const cell = (list: Money[]) => (
    <td>
      {written(list, (m) => m.net)}
      {list.some((m) => m.credits !== 0) && (
        <span className="costs-before">{t("costs.beforeCredits", { amount: written(list, (m) => m.gross) })}</span>
      )}
    </td>
  );

  // A past month is whole only when the vendor has counted up to its end.
  // The vendor fills the export in late, and by order of time: until it
  // gets there, the column says up to which day it goes.
  const last = now.lastCounted ?? before.lastCounted;
  const whole = (a: CostsAnswer) => Boolean(last && a.to && new Date(last) >= new Date(a.to));
  // A day is the vendor's day: the month turns in the vendor's time zone.
  const day = (value: string) =>
    new Intl.DateTimeFormat(language, { dateStyle: "medium", timeZone: now.zone ?? before.zone ?? "UTC" }).format(new Date(value));
  const past = (a: CostsAnswer, m: string) => {
    if (whole(a)) return t("costs.month.whole", { month: monthName(m) });
    return a.countedUntil
      ? t("costs.month.upTo", { month: monthName(m), day: day(a.countedUntil) })
      : t("costs.month.none", { month: monthName(m) });
  };
  const nowTitle = current ? t("costs.month.soFar", { month: monthName(month) }) : past(now, month);
  const beforeTitle = past(before, monthMoved(month, -1));
  const partial = (!current && !whole(now)) || !whole(before);
  const later = monthMoved(month, 1);

  const table = (id: string, title: string, first: string, rows: Line[], total: string | null) => (
    <section className="costs-part" aria-labelledby={id}>
      <h2 id={id}>{title}</h2>
      <table aria-labelledby={id}>
        <thead>
          <tr>
            <th scope="col">{first}</th>
            <th scope="col">{nowTitle}</th>
            <th scope="col">{beforeTitle}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((line) => (
            <tr key={line.key}>
              <th scope="row">
                {line.to ? <a href={line.to}>{line.name}</a> : line.name}
                {line.note && <span className="costs-before">{line.note}</span>}
              </th>
              {cell(line.now)}
              {cell(line.before)}
            </tr>
          ))}
          {total && (
            <tr className="costs-total">
              <th scope="row">{total}</th>
              {cell(added(rows.map((r) => r.now)))}
              {cell(added(rows.map((r) => r.before)))}
            </tr>
          )}
        </tbody>
      </table>
    </section>
  );

  const platform = lines(now.platform ?? [], before.platform ?? [], (b) => ({ name: b.name || b.box, to: PLATFORM_PATH }));
  const mislabelled = lines(now.mislabelled ?? [], before.mislabelled ?? [], (b) => ({ name: b.name || b.box }));
  // What the console does not manage: the boxes made outside, then the
  // boxes the account does not see any more, then what is tied to no box.
  const outside = [
    ...lines(now.notManaged ?? [], before.notManaged ?? [], (b) => ({ name: b.name || b.box, to: NOT_MANAGED_PATH })),
    ...lines(now.other ?? [], before.other ?? [], (b) =>
      b.box ? { name: b.box, note: t("costs.gone") } : { name: t("costs.noBox") },
    ),
  ];
  const projects = [...new Set([...(now.projects ?? []), ...(before.projects ?? [])].map((p) => p.name))].sort();
  const environments = (list: ProjectCost[] | undefined, project: string) =>
    list?.find((p) => p.name === project)?.environments ?? [];

  return (
    <main className="costs">
      <h1>{t("costs.title")}</h1>
      <p className="costs-header">
        {[monthName(month), ...currencies].join(" · ")}
        {" · "}
        {now.countedUntil ? t("costs.counted", { when: moment(now.countedUntil) }) : t("costs.notCounted")}
      </p>
      <p className="costs-note">{t("costs.delay")}</p>
      {partial && (
        <p className="costs-partial" role="alert">
          {last ? t("costs.partial", { when: moment(last) }) : t("costs.partial.none")}
        </p>
      )}
      <nav className="costs-months" aria-label={t("costs.months")}>
        <a href={`${COSTS_PATH}?month=${monthMoved(month, -1)}`}>{t("costs.earlier")}</a>
        {!current && <a href={later >= thisMonth ? COSTS_PATH : `${COSTS_PATH}?month=${later}`}>{t("costs.later")}</a>}
      </nav>

      <section className="costs-part" aria-labelledby="costs-summary">
        <h2 id="costs-summary">{t("costs.summary")}</h2>
        <table aria-labelledby="costs-summary">
          <thead>
            <tr>
              <th scope="col">{t("costs.summary.what")}</th>
              <th scope="col">{nowTitle}</th>
              <th scope="col">{beforeTitle}</th>
            </tr>
          </thead>
          <tbody>
            <tr>
              <th scope="row">{t("costs.summary.gross")}</th>
              <td>{written(now.total ?? [], (m) => m.gross)}</td>
              <td>{written(before.total ?? [], (m) => m.gross)}</td>
            </tr>
            <tr>
              <th scope="row">{t("costs.summary.credits")}</th>
              <td>{written(now.total ?? [], (m) => m.credits)}</td>
              <td>{written(before.total ?? [], (m) => m.credits)}</td>
            </tr>
            <tr className="costs-total">
              <th scope="row">{t("costs.summary.net")}</th>
              <td>{written(now.total ?? [], (m) => m.net)}</td>
              <td>{written(before.total ?? [], (m) => m.net)}</td>
            </tr>
          </tbody>
        </table>
      </section>

      {platform.length > 0 ? (
        table("costs-platform", t("costs.platform"), t("costs.part"), platform, t("costs.total"))
      ) : (
        <section className="costs-part" aria-labelledby="costs-platform">
          <h2 id="costs-platform">{t("costs.platform")}</h2>
          <p className="costs-note">{t("costs.platform.none")}</p>
        </section>
      )}

      <section className="costs-part" aria-labelledby="costs-projects">
        <h2 id="costs-projects">{t("costs.projects")}</h2>
        {projects.length === 0 && <p className="costs-note">{t("costs.projects.none")}</p>}
        {projects.map((project) => {
          const rows = lines(environments(now.projects, project), environments(before.projects, project), (b) => ({
            name: b.name || b.box,
          }));
          return (
            <div key={project}>{table(`costs-project-${project}`, project, t("costs.environment"), rows, t("costs.totalOf", { name: project }))}</div>
          );
        })}
      </section>

      {mislabelled.length > 0 && table("costs-mislabelled", t("costs.mislabelled"), t("costs.box"), mislabelled, t("costs.total"))}
      {outside.length > 0 && table("costs-outside", t("place.notManaged"), t("costs.box"), outside, t("costs.total"))}
    </main>
  );
}
