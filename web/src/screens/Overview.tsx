import { useEffect, useState, type ReactNode } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { CONNECTIONS_PATH, type Connection } from "./Connections";
import { COSTS_API, COSTS_PATH, amountWritten, type CostsAnswer, type Money } from "./Costs";
import "./overview.css";

export const PROJECTS_API = "/api/projects";
export const CLOUD_API = "/api/cloud";
const PLATFORM_PATH = "/console/platform";
const NOT_MANAGED_PATH = "/console/not-managed";
// Where the addresses of the environments live (docs/naming.md).
const DOMAIN = "aleogr.dev";
// The project of the labels that is the shared platform, and not a project.
const PLATFORM = "shared";

type Repository = { name: string; owner: string; link: string };
type ProjectFile = { found: boolean; valid: boolean; problems?: { where: string; what: string }[]; link?: string; content?: unknown };
export type ProjectsAnswer = {
  projects?: { repository: Repository; file: ProjectFile }[];
  notRead?: { repository: Repository; kind: string; why: string }[];
  withoutFile?: number;
};

type CloudEnvironment = {
  name: string;
  box: { id: string };
  components?: { name: string; resources?: unknown[] }[];
  shared?: unknown[];
  notManaged?: unknown[];
};
type LooseBox = { box: { id: string }; resources?: unknown[] };
export type CloudAnswer = {
  projects?: { name: string; environments?: CloudEnvironment[] }[];
  mislabelled?: LooseBox[];
  notManaged?: LooseBox[];
};

// One environment of a project: what the project file says and whether it
// is in the cloud. inCloud is null when the cloud was not read.
export type Row = {
  name: string;
  inFile: boolean;
  inCloud: boolean | null;
  resources: number;
  tenants: number | null;
  address: string | null;
  database: "shared" | "own" | "none" | null;
};

// One project: a repository with a project file, or labels in the cloud
// that name a project no repository was found for.
export type Block = {
  key: string;
  name: string;
  displayName: string;
  test: boolean;
  phase: "incubation" | "launched" | null;
  repository: Repository | null;
  file: ProjectFile | null;
  rows: Row[];
};

const record = (v: unknown): Record<string, unknown> => (v && typeof v === "object" && !Array.isArray(v) ? (v as Record<string, unknown>) : {});
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);
const word = (v: unknown): string => (typeof v === "string" ? v : "");

// What one environment says in the project file. The file may be invalid:
// nothing is taken for granted.
function fromFile(project: string, raw: unknown): Omit<Row, "inCloud" | "resources"> | null {
  const e = record(raw);
  const name = word(e.name);
  if (!name) return null;
  const address = record(e.address);
  const kind = word(address.kind);
  const instance = word(record(e.database).instance);
  return {
    name,
    inFile: true,
    tenants: Array.isArray(e.tenants) ? e.tenants.length : null,
    address: kind === "own" ? word(address.domain) || null : kind === "aleogr" && project ? `${project}-${name}.${DOMAIN}` : null,
    database: e.database === null ? "none" : instance === "shared" || instance === "own" ? instance : null,
  };
}

const resourcesOf = (e: CloudEnvironment) =>
  (e.components ?? []).reduce((n, c) => n + (c.resources ?? []).length, 0) + (e.shared ?? []).length;

// The projects found, each with its environments: the ones of the project
// file in the order of the file, then the ones only the cloud has. The
// cloud may not have been read (null).
export function joined(projects: ProjectsAnswer, cloud: CloudAnswer | null): Block[] {
  const inCloud = new Map((cloud?.projects ?? []).map((p) => [p.name, p.environments ?? []]));
  const seen = new Set<string>();
  const blocks: Block[] = (projects.projects ?? []).map(({ repository, file }) => {
    const content = record(file.content);
    const name = word(content.name) || repository.name;
    seen.add(name);
    const environments = list(content.environments);
    const rows: Row[] = [];
    const there = inCloud.get(name) ?? [];
    for (const raw of environments) {
      const said = fromFile(word(content.name), raw);
      if (!said || rows.some((r) => r.name === said.name)) continue;
      const box = there.find((e) => e.name === said.name);
      rows.push({ ...said, inCloud: cloud ? !!box : null, resources: box ? resourcesOf(box) : 0 });
    }
    for (const e of there) {
      if (!rows.some((r) => r.name === e.name)) {
        rows.push({ name: e.name, inFile: false, inCloud: true, resources: resourcesOf(e), tenants: null, address: null, database: null });
      }
    }
    const launched = environments.some((raw) => word(record(raw).access) === "open" && word(record(record(raw).address).kind) === "own");
    return {
      key: `${repository.owner}/${repository.name}`,
      name,
      displayName: word(content.displayName) || name,
      test: content.test === true,
      phase: file.valid ? (launched ? "launched" : "incubation") : null,
      repository,
      file,
      rows,
    };
  });
  for (const [name, environments] of inCloud) {
    if (name === PLATFORM || seen.has(name)) continue;
    blocks.push({
      key: `cloud/${name}`,
      name,
      displayName: name,
      test: false,
      phase: null,
      repository: null,
      file: null,
      rows: environments.map((e) => ({ name: e.name, inFile: false, inCloud: true, resources: resourcesOf(e), tenants: null, address: null, database: null })),
    });
  }
  return blocks.sort((a, b) => a.displayName.localeCompare(b.displayName) || a.key.localeCompare(b.key));
}

// Why the service would not read: the connection is missing or expired
// (409, told apart by what it says), or the account may not read (403).
type Stopped = "not connected" | "expired" | "refused";
type Read<T> = { state: "reading" } | { state: "failed" } | { state: Stopped } | { state: "read"; answer: T };

function ask<T>(url: string): Promise<Read<T>> {
  return fetch(url, { credentials: "same-origin" })
    .then((answer): Promise<Read<T>> | Read<T> => {
      if (answer.status === 403) return { state: "refused" };
      if (answer.status === 409) {
        return Promise.resolve()
          .then(() => answer.json())
          .then((said: { error?: string }): Read<T> => ({ state: said.error === "expired" ? "expired" : "not connected" }))
          .catch((): Read<T> => ({ state: "not connected" }));
      }
      if (!answer.ok) return { state: "failed" };
      return (answer.json() as Promise<T>).then((body): Read<T> => ({ state: "read", answer: body }));
    })
    .catch((): Read<T> => ({ state: "failed" }));
}

// One reading of an address of the service, read again at each turn.
function useRead<T>(url: string, turn: number): Read<T> {
  const [read, setRead] = useState<Read<T>>({ state: "reading" });
  useEffect(() => {
    let current = true;
    setRead({ state: "reading" });
    ask<T>(url).then((r) => current && setRead(r));
    return () => {
      current = false;
    };
  }, [url, turn]);
  return read;
}

// The three signs differ in shape, not only in color (layout, Overview).
function Sign({ kind }: { kind: "attention" | "absent" }) {
  return (
    <svg className={`overview-sign overview-sign-${kind}`} viewBox="0 0 12 12" width="12" height="12" aria-hidden="true" focusable="false">
      {kind === "attention" ? <path d="M6 1 11.5 11h-11z" /> : <circle cx="6" cy="6" r="4.25" />}
    </svg>
  );
}

type Attention = { key: string; text: string; to?: string; outside?: boolean };

export function Overview({ connections, turn = 0 }: { connections: Connection[] | null; turn?: number }) {
  const { t, language } = useI18n();
  const projects = useRead<ProjectsAnswer>(PROJECTS_API, turn);
  const cloud = useRead<CloudAnswer>(CLOUD_API, turn);
  const costs = useRead<CostsAnswer>(COSTS_API, turn);

  const vendor = (name: string) => t(`connections.vendor.${name}` as TextKey);
  const written = (amounts: Money[] | undefined, total: Money[]) => {
    const all = amounts && amounts.length > 0 ? amounts : total.map((m) => ({ ...m, net: 0 }));
    return all.length > 0 ? all.map((m) => amountWritten(language, m.net, m.currency)).join(" + ") : t("costs.nothing");
  };
  // Why something was not read, in a sentence.
  const why = (state: "reading" | "failed" | Stopped, who: string) =>
    state === "reading" ? t("overview.reading") : t(`overview.unread.${state}` as TextKey, { vendor: who });

  const cloudRead = cloud.state === "read" ? cloud.answer : null;
  const spent = costs.state === "read" && costs.answer.able ? costs.answer : null;
  const blocks = projects.state === "read" ? joined(projects.answer, cloudRead) : [];
  const real = blocks.filter((b) => !b.test);
  const tests = blocks.filter((b) => b.test);
  const environmentCost = (project: string, environment: string) =>
    spent?.projects?.find((p) => p.name === project)?.environments.find((e) => e.name === environment)?.costs;

  // Part 2: only what asks for action.
  const attention: Attention[] = [];
  for (const c of connections ?? []) {
    if (c.status !== "connected") {
      attention.push({
        key: `connection ${c.vendor}`,
        text: t("overview.attention.connection", { vendor: vendor(c.vendor), status: t(`connections.status.${c.status}` as TextKey) }),
        to: CONNECTIONS_PATH,
      });
    }
  }
  const sources: [string, Read<unknown>, string][] = [
    ["overview.projects", projects, "github"],
    ["overview.cloud", cloud, "gcp"],
    ["place.costs", costs, "gcp"],
  ];
  for (const [what, read] of sources) {
    if (read.state === "failed" || read.state === "refused") {
      attention.push({ key: `unread ${what}`, text: t("overview.attention.unread", { what: t(what as TextKey) }) });
    }
  }
  if (projects.state === "read") {
    for (const n of projects.answer.notRead ?? []) {
      attention.push({
        key: `file ${n.repository.owner}/${n.repository.name}`,
        text: t("overview.attention.fileUnread", { repository: `${n.repository.owner}/${n.repository.name}` }),
        to: n.repository.link,
        outside: true,
      });
    }
  }
  for (const b of blocks) {
    if (b.file && !b.file.valid) {
      attention.push({ key: `invalid ${b.key}`, text: t("overview.attention.invalid", { project: b.displayName }), to: b.file.link, outside: true });
    }
    if (!b.repository) attention.push({ key: `lost ${b.key}`, text: t("overview.attention.noRepository", { project: b.name }) });
    for (const r of b.rows) {
      if (r.inCloud === false) {
        attention.push({ key: `absent ${b.key} ${r.name}`, text: t("overview.attention.notInCloud", { environment: r.name, project: b.displayName }) });
      } else if (!r.inFile && b.repository) {
        attention.push({ key: `extra ${b.key} ${r.name}`, text: t("overview.attention.notInFile", { environment: r.name, project: b.displayName }) });
      }
    }
  }
  const allRead = !!connections && sources.every(([, read]) => read.state !== "reading");

  // Part 1: four short items, each a link to its place.
  const total = connections?.length ?? 0;
  const outside = cloudRead
    ? {
        boxes: (cloudRead.notManaged ?? []).length,
        resources:
          (cloudRead.notManaged ?? []).reduce((n, b) => n + (b.resources ?? []).length, 0) +
          (cloudRead.projects ?? []).reduce((n, p) => n + (p.environments ?? []).reduce((m, e) => m + (e.notManaged ?? []).length, 0), 0),
      }
    : null;
  const moment = (value: string) => new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" }).format(new Date(value));
  const items: { key: string; to: string; label: string; value: string; note?: string }[] = [
    {
      key: "connections",
      to: CONNECTIONS_PATH,
      label: t("connections.title"),
      value: connections
        ? t("connections.count", { connected: connections.filter((c) => c.status === "connected").length, total })
        : t("overview.reading"),
    },
    {
      key: "platform",
      to: PLATFORM_PATH,
      label: t("place.platform"),
      value: cloudRead
        ? t((cloudRead.projects ?? []).some((p) => p.name === PLATFORM) ? "overview.platform.created" : "overview.platform.none")
        : why(cloud.state as "reading", vendor("gcp")),
    },
    {
      key: "notManaged",
      to: NOT_MANAGED_PATH,
      label: t("place.notManaged"),
      value: outside ? t("overview.notManaged.count", outside) : why(cloud.state as "reading", vendor("gcp")),
      note: outside ? t("overview.notManaged.note") : undefined,
    },
  ];
  // The cost item exists only if reading costs is possible.
  if (!(costs.state === "read" && !costs.answer.able)) {
    items.push({
      key: "costs",
      to: COSTS_PATH,
      label: t("overview.cost"),
      value: spent ? written(spent.total, []) : why(costs.state as "reading", vendor("gcp")),
      note: spent ? (spent.countedUntil ? t("costs.counted", { when: moment(spent.countedUntil) }) : t("costs.notCounted")) : undefined,
    });
  }

  const status = (r: Row): ReactNode => {
    if (r.inCloud === null) return t("overview.status.unread");
    if (!r.inCloud) {
      return (
        <>
          <Sign kind="absent" />
          {t("overview.status.absent")}
        </>
      );
    }
    return (
      <>
        {!r.inFile && <Sign kind="attention" />}
        {t("overview.status.present", { count: r.resources })}
        {!r.inFile && <span className="overview-small">{t("overview.status.notInFile")}</span>}
      </>
    );
  };

  const block = (b: Block) => {
    const present = b.rows.filter((r) => r.inCloud).length;
    return (
      <details key={b.key} className="overview-project" open>
        <summary>
          <h3>{b.displayName}</h3>
          <span className="overview-chips">
            {b.displayName !== b.name && <span>{b.name}</span>}
            {b.phase && <span>{t(`overview.phase.${b.phase}`)}</span>}
            <span>
              {cloudRead
                ? t("overview.environments.inCloud", { count: b.rows.length, present })
                : t("overview.environments", { count: b.rows.length })}
            </span>
          </span>
        </summary>
        <p className="overview-about">
          {b.repository ? (
            <>
              {t("overview.repository")}{" "}
              <a href={b.repository.link} target="_blank" rel="noreferrer">{`${b.repository.owner}/${b.repository.name}`}</a>
              {" · "}
              {b.file?.valid ? (
                t("overview.file.valid")
              ) : (
                <>
                  <Sign kind="attention" />
                  {t("overview.file.invalid", { count: (b.file?.problems ?? []).length })}
                </>
              )}
              {b.file?.link && (
                <>
                  {" · "}
                  <a href={b.file.link} target="_blank" rel="noreferrer">
                    {t("overview.file.see")}
                  </a>
                </>
              )}
            </>
          ) : (
            <>
              <Sign kind="attention" />
              {t("overview.repository.none")}
            </>
          )}
        </p>
        {b.rows.length === 0 ? (
          <p className="overview-about">{t("overview.environments.none")}</p>
        ) : (
          <div className="overview-scroll" role="group" aria-label={t("overview.environments.of", { project: b.displayName })} tabIndex={0}>
            <table>
              <thead>
                <tr>
                  <th scope="col">{t("costs.environment")}</th>
                  <th scope="col">{t("overview.column.status")}</th>
                  <th scope="col">{t("overview.column.tenants")}</th>
                  <th scope="col">{t("overview.column.address")}</th>
                  <th scope="col">{t("overview.column.database")}</th>
                  {spent && <th scope="col">{t("overview.column.cost")}</th>}
                </tr>
              </thead>
              <tbody>
                {b.rows.map((r) => (
                  <tr key={r.name}>
                    <th scope="row">{r.name}</th>
                    <td>{status(r)}</td>
                    <td>{r.tenants ?? t("overview.unknown")}</td>
                    <td>{r.address ?? t("overview.unknown")}</td>
                    <td>{r.database ? t(`overview.database.${r.database}`) : t("overview.unknown")}</td>
                    {spent && <td className="overview-amount">{written(environmentCost(b.name, r.name), spent.total ?? [])}</td>}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </details>
    );
  };

  return (
    <main className="overview">
      <h1>{t("place.overview")}</h1>

      <ul className="overview-summary" aria-label={t("overview.summary")}>
        {items.map((item) => (
          <li key={item.key}>
            <a href={item.to}>
              <span className="overview-label">{item.label}</span>
              <span className="overview-value">{item.value}</span>
              {item.note && <span className="overview-small">{item.note}</span>}
            </a>
          </li>
        ))}
      </ul>

      <section aria-labelledby="overview-attention">
        <h2 id="overview-attention">{t("overview.attention")}</h2>
        {attention.length > 0 ? (
          <ul className="overview-attention">
            {attention.map((a) => (
              <li key={a.key}>
                <Sign kind="attention" />
                {a.to ? (
                  <a href={a.to} {...(a.outside ? { target: "_blank", rel: "noreferrer" } : {})}>
                    {a.text}
                  </a>
                ) : (
                  a.text
                )}
              </li>
            ))}
          </ul>
        ) : (
          <p className="overview-about">{t(allRead ? "overview.attention.none" : "overview.reading")}</p>
        )}
      </section>

      <section aria-labelledby="overview-projects">
        <h2 id="overview-projects">{t("overview.projects")}</h2>
        {projects.state !== "read" ? (
          <p className="overview-about" role={projects.state === "reading" ? undefined : "alert"}>
            {why(projects.state, vendor("github"))}
            {(projects.state === "not connected" || projects.state === "expired") && (
              <>
                {" "}
                <a href={CONNECTIONS_PATH}>{t("frame.warning.link")}</a>
              </>
            )}
          </p>
        ) : (
          <>
            {real.length === 0 && <p className="overview-about">{t("overview.projects.none")}</p>}
            {real.map(block)}
          </>
        )}
      </section>

      {tests.length > 0 && (
        <section aria-labelledby="overview-tests">
          <h2 id="overview-tests">{t("overview.tests")}</h2>
          <p className="overview-about">{t("overview.tests.about")}</p>
          {tests.map(block)}
        </section>
      )}
    </main>
  );
}
