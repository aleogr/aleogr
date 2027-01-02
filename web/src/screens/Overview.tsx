import { type ReactNode } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { CONNECTIONS_PATH, type Connection } from "./Connections";
import { COSTS_API, COSTS_PATH, amountWritten, type CostsAnswer, type Money } from "./Costs";
import { Sign, counted, summarized, useRead, versionsOf, type Counted, type Read, type Resource, type Stopped } from "./readings";
import "./signs.css";
import { NEW_PROJECT_PATH } from "./NewProject";
import "./overview.css";

export const PROJECTS_API = "/api/projects";
export const CLOUD_API = "/api/cloud";
// The doors of the console: the addresses of the environments as they
// stand at the vendor.
export const DOORS_API = "/api/doors";
// to: the address only sends the visitor there (the clean alias of a project
// that is open on its own domain).
export type Door = { address: string; name: string; project: string; environment: string; closed: boolean; own?: boolean; to?: string };
// lists: the guest lists of tenants, which may stand with no address left
// when a removal stopped in the middle.
export type TenantList = { project: string; environment: string; tenant: string; address: string };
export type DoorsAnswer = { doors?: Door[]; lists?: TenantList[] };
// The door of an environment, when it stands at the address the file tells.
export function doorOf(doors: Door[], project: string, environment: string, address: string | null): Door | undefined {
  return doors.find((d) => d.project === project && d.environment === environment && d.address.toLowerCase() === (address ?? "").toLowerCase());
}
// Where the clean alias of a project sends the visitor, once it is open on
// its own domain (decision 78). Empty: it does not.
export const aliasTo = (doors: Door[], project: string) => doors.find((d) => d.project === project && d.address === `${project}.${DOMAIN}`)?.to ?? "";
const PLATFORM_PATH = "/console/platform";
const NOT_MANAGED_PATH = "/console/not-managed";
// Where the addresses of the environments live (docs/naming.md).
export const DOMAIN = "aleogr.dev";
// The project of the labels that is the shared platform, and not a project.
const PLATFORM = "shared";

export type Repository = { name: string; owner: string; link: string };
export type ProjectFile = { found: boolean; valid: boolean; problems?: { where: string; what: string }[]; link?: string; content?: unknown };
export type ProjectsAnswer = {
  projects?: { repository: Repository; file: ProjectFile }[];
  notRead?: { repository: Repository; kind: string; why: string }[];
  withoutFile?: number;
};

export type CloudEnvironment = {
  name: string;
  box: { id: string; name?: string; link?: string };
  components?: { name: string; resources?: Resource[] }[];
  shared?: Resource[];
  tenants?: { name: string; resources?: Resource[] }[];
  notManaged?: Resource[];
  notRead?: { what: string; kind: string; why: string }[];
};
type LooseBox = { box: { id: string }; resources?: unknown[]; notRead?: { what: string; kind: string; why: string }[] };
export type CloudAnswer = {
  projects?: { name: string; environments?: CloudEnvironment[] }[];
  mislabelled?: LooseBox[];
  notManaged?: LooseBox[];
};

// One environment of a project: what the project file says and whether it
// is in the cloud. inCloud is null while the cloud is not read.
export type Row = {
  name: string;
  inFile: boolean;
  inCloud: boolean | null;
  // The resources of the system, counted by status; the ones dedicated to
  // tenants are counted apart (decision 46).
  system: Counted;
  ofTenants: Counted;
  // The versions the programs of the system run: one, several or none.
  versions: string[];
  // What the file says and what the cloud has, whole, for the screens below.
  said: Record<string, unknown> | null;
  box: CloudEnvironment | null;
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

export const record = (v: unknown): Record<string, unknown> => (v && typeof v === "object" && !Array.isArray(v) ? (v as Record<string, unknown>) : {});
export const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);
export const word = (v: unknown): string => (typeof v === "string" ? v : "");

// What one environment says in the project file. The file may be invalid:
// nothing is taken for granted.
function fromFile(project: string, raw: unknown): Omit<Row, "inCloud" | "system" | "ofTenants" | "versions" | "box"> | null {
  const e = record(raw);
  const name = word(e.name);
  if (!name) return null;
  const address = record(e.address);
  const kind = word(address.kind);
  const instance = word(record(e.database).instance);
  return {
    name,
    inFile: true,
    said: e,
    tenants: Array.isArray(e.tenants) ? e.tenants.length : null,
    address: kind === "own" ? word(address.domain) || null : kind === "aleogr" && project ? `${project}-${name}.${DOMAIN}` : null,
    database: e.database === null ? "none" : instance === "shared" || instance === "own" ? instance : null,
  };
}

// The managed resources of the system in an environment: the ones of each
// component and the ones of the environment as a whole.
export const systemOf = (e: CloudEnvironment): Resource[] => [...(e.shared ?? []), ...(e.components ?? []).flatMap((c) => c.resources ?? [])];
const tenantsOf = (e: CloudEnvironment): Resource[] => (e.tenants ?? []).flatMap((t) => t.resources ?? []);
const inBox = (e: CloudEnvironment | undefined) => ({
  system: counted(e ? systemOf(e) : []),
  ofTenants: counted(e ? tenantsOf(e) : []),
  versions: e ? versionsOf(systemOf(e)) : [],
  box: e ?? null,
});

// The name of a project: what its file says or, when it says nothing, the
// name of its repository.
export const projectName = (p: { repository: Repository; file: ProjectFile }) => word(record(p.file.content).name) || p.repository.name;

// Where the screen of an environment is.
export const environmentPath = (project: string, environment: string) =>
  `/console/projects/${encodeURIComponent(project)}/${encodeURIComponent(environment)}`;

// The projects found, each with its environments: the ones of the project
// file in the order of the file, then the ones only the cloud has. The
// cloud and the doors may not have been read (null).
export function joined(projects: ProjectsAnswer, cloud: CloudAnswer | null, doors: Door[] | null = null): Block[] {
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
      rows.push({ ...said, inCloud: cloud ? !!box : null, ...inBox(box) });
    }
    for (const e of there) {
      if (!rows.some((r) => r.name === e.name)) {
        rows.push({ name: e.name, inFile: false, inCloud: true, ...inBox(e), said: null, tenants: null, address: null, database: null });
      }
    }
    // Launched is what anyone opens (decision 24): the file says what is
    // wanted, and the door what is. Its doors not read, nobody knows.
    const wanted = environments.map(record).filter((e) => word(e.access) === "open" && word(record(e.address).kind) === "own");
    const launched = wanted.some((e) => doorOf(doors ?? [], name, word(e.name), word(record(e.address).domain))?.closed === false);
    return {
      key: `${repository.owner}/${repository.name}`,
      name,
      displayName: word(content.displayName) || name,
      test: content.test === true,
      phase: !file.valid || (wanted.length > 0 && !doors) ? null : launched ? "launched" : "incubation",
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
      rows: environments.map((e) => ({ name: e.name, inFile: false, inCloud: true, ...inBox(e), said: null, tenants: null, address: null, database: null })),
    });
  }
  return blocks.sort((a, b) => a.displayName.localeCompare(b.displayName) || a.key.localeCompare(b.key));
}

// The components of the project file that an environment in the cloud does
// not run yet. When what runs there was not read, nothing is said.
function missingIn(b: Block, r: Row): string[] {
  // A region that did not answer matters only when the environment is there.
  const elsewhere = (why: string) => !why.split(", ").includes(word(r.said?.region));
  const unread = (r.box?.notRead ?? []).some((n) => n.what.startsWith("Cloud Run") && n.kind !== "turned off" && !(n.kind === "some regions" && elsewhere(n.why)));
  if (!r.inFile || !r.box || unread) return [];
  const runs = systemOf(r.box).map((x) => x.name);
  return list(record(b.file?.content).components)
    .map((c) => word(record(c).name))
    .filter((name) => name && !runs.includes(`${b.name}-${name}`));
}

export type Attention = { key: string; text: string; to?: string; outside?: boolean };

// Where the screen of a project is.
export const projectPath = (project: string) => `/console/projects/${encodeURIComponent(project)}`;

// What needs attention in one project, one line each.
export function attentionOf(t: (key: TextKey, values?: Record<string, string | number>) => string, b: Block): Attention[] {
  const attention: Attention[] = [];
  if (b.file && !b.file.valid) {
    attention.push({ key: `invalid ${b.key}`, text: t("overview.attention.invalid", { project: b.displayName }), to: b.file.link, outside: true });
  }
  if (!b.repository) attention.push({ key: `lost ${b.key}`, text: t("overview.attention.noRepository", { project: b.name }) });
  for (const r of b.rows) {
    if (r.system.attention > 0) {
      attention.push({
        key: `failing ${b.key} ${r.name}`,
        text: t("overview.attention.failing", { count: r.system.attention, environment: r.name, project: b.displayName }),
        to: environmentPath(b.name, r.name),
      });
    }
    if (r.ofTenants.attention > 0) {
      attention.push({
        key: `failing tenants ${b.key} ${r.name}`,
        text: t("overview.attention.failingTenants", { count: r.ofTenants.attention, environment: r.name, project: b.displayName }),
        to: environmentPath(b.name, r.name),
      });
    }
    const missing = b.file?.valid ? missingIn(b, r) : [];
    if (missing.length > 0) {
      attention.push({
        key: `missing ${b.key} ${r.name}`,
        text: t("overview.attention.missing", { environment: r.name, project: b.displayName, names: missing.join(", ") }),
        to: environmentPath(b.name, r.name),
      });
    }
    if (r.inCloud === false) {
      attention.push({ key: `absent ${b.key} ${r.name}`, text: t("overview.attention.notInCloud", { environment: r.name, project: b.displayName }) });
    } else if (!r.inFile && b.repository) {
      attention.push({ key: `extra ${b.key} ${r.name}`, text: t("overview.attention.notInFile", { environment: r.name, project: b.displayName }), to: environmentPath(b.name, r.name) });
    }
  }
  return attention;
}

export function Overview({ connections, turn = 0 }: { connections: Connection[] | null; turn?: number }) {
  const { t, language } = useI18n();
  const projects = useRead<ProjectsAnswer>(PROJECTS_API, turn);
  const cloud = useRead<CloudAnswer>(CLOUD_API, turn);
  const costs = useRead<CostsAnswer>(COSTS_API, turn);
  // The doors are one more thing to know: not read, the address is plain text.
  const doorsRead = useRead<DoorsAnswer>(DOORS_API, turn);
  const doors = doorsRead.state === "read" ? (doorsRead.answer.doors ?? []) : [];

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
  const blocks = projects.state === "read" ? joined(projects.answer, cloudRead, doorsRead.state === "read" ? doors : null) : [];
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
  for (const b of blocks) attention.push(...attentionOf(t, b));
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

  // The summary of the status of many resources, as a count.
  const summary = (c: Counted): ReactNode => {
    const s = summarized(c);
    return (
      <>
        {s.sign && <Sign kind={s.sign} />}
        {t(`status.summary.${s.key}`, { ...c })}
        {s.unknown > 0 && <span className="overview-small">{t("status.summary.alsoUnknown", { unknown: s.unknown })}</span>}
      </>
    );
  };
  const status = (r: Row): ReactNode => {
    if (r.inCloud === null) return t(cloud.state === "reading" ? "overview.reading" : "overview.status.unread");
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
        {summary(r.system)}
        {!r.inFile && <span className="overview-small">{t("overview.status.notInFile")}</span>}
      </>
    );
  };
  // One version when every program runs the same; otherwise "Mixed".
  const version = (versions: string[]) =>
    versions.length === 0 ? t("version.none") : versions.length === 1 ? versions[0] : t("version.mixed", { count: versions.length });
  // Tenants: how many the file lists and, apart from the system, the status
  // of what is dedicated to them.
  const tenants = (r: Row): ReactNode => (
    <>
      {r.tenants ?? (r.ofTenants.total > 0 ? "" : t("overview.unknown"))}
      {r.ofTenants.total > 0 && <span className="overview-small">{summary(r.ofTenants)}</span>}
    </>
  );

  const block = (b: Block) => {
    const present = b.rows.filter((r) => r.inCloud).length;
    return (
      <details key={b.key} className="overview-project" open>
        <summary>
          <h3>
            <a href={projectPath(b.name)}>{b.displayName}</a>
          </h3>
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
          <div className="overview-cards">
            <ul className="overview-environments" aria-label={t("overview.environments.of", { project: b.displayName })}>
              {b.rows.map((r) => (
                <li key={r.name}>
                  <div className="overview-head">
                    <h4>
                      <a href={environmentPath(b.name, r.name)}>{r.name}</a>
                    </h4>
                    <p className="overview-status" aria-label={t("overview.column.status")}>
                      {status(r)}
                    </p>
                  </div>
                  <dl>
                    <div className="overview-address">
                      <dt>{t("overview.column.address")}</dt>
                      <dd>
                        {doorOf(doors, b.name, r.name, r.address) ? (
                          <a href={`https://${r.address}`} target="_blank" rel="noreferrer">
                            {r.address}
                          </a>
                        ) : (
                          (r.address ?? t("overview.unknown"))
                        )}
                      </dd>
                    </div>
                    <div>
                      <dt>{t("overview.column.version")}</dt>
                      <dd>{r.inCloud ? version(r.versions) : ""}</dd>
                    </div>
                    <div>
                      <dt>{t("overview.column.tenants")}</dt>
                      <dd>{tenants(r)}</dd>
                    </div>
                    <div>
                      <dt>{t("overview.column.database")}</dt>
                      <dd>{r.database ? t(`overview.database.${r.database}`) : t("overview.unknown")}</dd>
                    </div>
                    {spent && (
                      <div className="overview-cost">
                        <dt>{t("overview.column.cost")}</dt>
                        <dd>{written(environmentCost(b.name, r.name), spent.total ?? [])}</dd>
                      </div>
                    )}
                  </dl>
                </li>
              ))}
              {b.repository && b.file?.valid && b.rows.some((r) => r.said) && (
                <li className="overview-add">
                  <a className="new-dashed" href={`/console/add-environment/${encodeURIComponent(b.name)}`}>
                    {"+ "}
                    {t("project.add")}
                  </a>
                </li>
              )}
            </ul>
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
            {real.map(block)}
            {/* The only way in to creating a project (layout, "Creating"). */}
            <a className="new-dashed overview-new" href={NEW_PROJECT_PATH}>
              <span aria-hidden="true">{t("new.plus")}</span> {t("overview.new")}
            </a>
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
