import { type ReactNode } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { AddEnvironmentBlock } from "./AddEnvironment";
import { AutomationPart } from "./Automation";
import { CONNECTIONS_PATH } from "./Connections";
import { COSTS_API, amountWritten, type CostsAnswer } from "./Costs";
import {
  CLOUD_API,
  DOORS_API,
  PROJECTS_API,
  attentionOf,
  environmentPath,
  joined,
  list,
  record,
  word,
  type CloudAnswer,
  type DoorsAnswer,
  type ProjectsAnswer,
  type Row,
} from "./Overview";
import { AddComponentBlock } from "./AddComponent";
import { changeComponentPath } from "./ChangeComponent";
import { launchPath } from "./Launch";
import { removeComponentPath } from "./RemoveComponent";
import { removeProjectPath } from "./RemoveProject";
import { Sign, counted, summarized, useRead, versionsOf, type Counted, type Resource, type Stopped } from "./readings";
import { saidOf } from "./said";
import "./signs.css";
import "./automation.css";
import "./promote.css";
import "./project.css";

// What the screen of a project was asked for: /console/projects/loja.
export function projectAsked(path: string): string | null {
  const found = /^\/console\/projects\/([^/]+)$/.exec(path);
  if (!found) return null;
  try {
    return decodeURIComponent(found[1]);
  } catch {
    return null;
  }
}

// The environments in the order versions travel: the ones that always run
// the newest, then each one after the environment it is promoted from, and
// last whatever is outside the chain.
export function travelled(rows: Row[]): Row[] {
  const source = (r: Row) => word(record(r.said?.versions).source);
  const from = (r: Row) => word(record(r.said?.versions).from);
  const placed = rows.filter((r) => source(r) === "latest");
  for (let grew = true; grew; ) {
    grew = false;
    for (const r of rows) {
      if (!placed.includes(r) && source(r) === "promoted" && placed.some((p) => p.name === from(r))) {
        placed.push(r);
        grew = true;
      }
    }
  }
  return [...placed, ...rows.filter((r) => !placed.includes(r))];
}

// The rest of the project file as name and value pairs: every key that is
// not shown above, by the path the file writes it at.
export function configuration(content: Record<string, unknown>): [string, string][] {
  const shown = ["name", "displayName", "test", "components", "environments"];
  const pairs: [string, string][] = [];
  const walk = (path: string, value: unknown) => {
    if (value && typeof value === "object" && !Array.isArray(value)) {
      for (const [key, inner] of Object.entries(value)) walk(path ? `${path}.${key}` : key, inner);
    } else if (Array.isArray(value)) {
      pairs.push([path, value.length > 0 ? value.map((v) => (typeof v === "string" ? v : JSON.stringify(v))).join(", ") : "[]"]);
    } else {
      pairs.push([path, typeof value === "string" ? value : JSON.stringify(value)]);
    }
  };
  for (const [key, value] of Object.entries(content)) if (!shown.includes(key)) walk(key, value);
  return pairs;
}

export function Project({ project, turn = 0 }: { project: string; turn?: number }) {
  const { t, language } = useI18n();
  const projects = useRead<ProjectsAnswer>(PROJECTS_API, turn);
  const cloud = useRead<CloudAnswer>(CLOUD_API, turn);
  const costs = useRead<CostsAnswer>(COSTS_API, turn);
  // The door tells whether anyone opens the project: until read, no phase.
  const doors = useRead<DoorsAnswer>(DOORS_API, turn);

  const vendor = (name: string) => t(`connections.vendor.${name}` as TextKey);
  const why = (state: "reading" | "failed" | Stopped, who: string) =>
    state === "reading" ? t("overview.reading") : t(`overview.unread.${state}` as TextKey, { vendor: who });

  if (projects.state === "reading" || cloud.state === "reading") {
    return (
      <main className="project">
        <h1>{project}</h1>
        <p className="project-note">{t("overview.reading")}</p>
      </main>
    );
  }
  const cloudRead = cloud.state === "read" ? cloud.answer : null;
  const block = joined(projects.state === "read" ? projects.answer : {}, cloudRead, doors.state === "read" ? (doors.answer.doors ?? []) : null).find((b) => b.name === project);
  const unread = (state: typeof projects.state, who: string) =>
    state !== "read" && (
      <p className="project-note" role="alert">
        {t(who === "github" ? "environment.unread.file" : "environment.unread.cloud")} {why(state as Stopped, vendor(who))}
        {(state === "not connected" || state === "expired") && (
          <>
            {" "}
            <a href={CONNECTIONS_PATH}>{t("frame.warning.link")}</a>
          </>
        )}
      </p>
    );
  if (!block) {
    return (
      <main className="project">
        <h1>{project}</h1>
        {unread(projects.state, "github")}
        {unread(cloud.state, "gcp")}
        {projects.state === "read" && cloud.state === "read" && <p className="project-note">{t("project.none")}</p>}
      </main>
    );
  }

  const content = record(block.file?.content);
  const columns = travelled(block.rows);
  const cost = costs.state === "read" && costs.answer.able ? costs.answer : null;
  const spent = (environment: string) => {
    const found = cost?.projects?.find((p) => p.name === project)?.environments.find((e) => e.name === environment)?.costs;
    const amounts = found && found.length > 0 ? found : (cost?.total ?? []).map((m) => ({ ...m, net: 0 }));
    return amounts.length > 0 ? amounts.map((m) => amountWritten(language, m.net, m.currency)).join(" + ") : t("costs.nothing");
  };

  // Part 2: what needs attention in this project alone.
  const attention = attentionOf(t, block);
  for (const problem of block.file?.valid === false ? (block.file.problems ?? []) : []) {
    attention.push({
      key: `problem ${problem.where} ${problem.what}`,
      text: problem.where ? t("project.attention.problem", { where: problem.where, what: problem.what }) : problem.what,
    });
  }

  const summary = (c: Counted): ReactNode => {
    const s = summarized(c);
    return (
      <>
        {s.sign && <Sign kind={s.sign} />}
        {t(`status.summary.${s.key}`, { ...c })}
        {s.unknown > 0 && <span className="project-small">{t("status.summary.alsoUnknown", { unknown: s.unknown })}</span>}
      </>
    );
  };
  const absent = (
    <>
      <Sign kind="absent" />
      {t("overview.status.absent")}
    </>
  );
  // What is in the cloud, or why nothing of it is told.
  const inCloud = (r: Row, there: () => ReactNode): ReactNode => (r.inCloud === null ? t("overview.status.unread") : r.inCloud ? there() : absent);
  const says = (r: Row) => (r.said ? saidOf(t, block.name, r.name, r.said) : null);
  const unknown = t("overview.unknown");

  // The upper rows: one property of the environments each.
  const upper: [string, (r: Row) => ReactNode][] = [
    [t("environment.versions"), (r) => says(r)?.versions ?? unknown],
    [
      t("overview.column.status"),
      (r) =>
        inCloud(r, () => (
          <>
            {summary(r.system)}
            {!r.inFile && <span className="project-small">{t("overview.status.notInFile")}</span>}
          </>
        )),
    ],
    [
      t("overview.column.tenants"),
      (r) => (
        <>
          {r.tenants ?? (r.ofTenants.total > 0 ? "" : unknown)}
          {r.ofTenants.total > 0 && <span className="project-small">{summary(r.ofTenants)}</span>}
        </>
      ),
    ],
    [t("overview.column.address"), (r) => r.address ?? unknown],
    [t("overview.column.database"), (r) => (r.database ? t(`overview.database.${r.database}`) : unknown)],
    [t("environment.region"), (r) => says(r)?.region ?? unknown],
    [
      t("environment.access"),
      // Open is what the file wants; until the launch ends nobody outside enters.
      (r) => (block.phase === "incubation" && word(r.said?.access) === "open" ? t("environment.access.launching") : (says(r)?.access ?? unknown)),
    ],
    [t("environment.alias"), (r) => says(r)?.alias ?? unknown],
  ];
  if (cost) upper.push([t("overview.column.cost"), (r) => spent(r.name)]);

  // The lower rows: the components of the file, then the ones only the
  // cloud has.
  const inFile = list(content.components)
    .map(record)
    .filter((c) => word(c.name));
  const names = inFile.map((c) => word(c.name));
  for (const r of columns) for (const c of r.box?.components ?? []) if (!names.includes(c.name)) names.push(c.name);
  // Only with a valid file in its repository can a component leave: the
  // removal starts there. One the file no longer has is halfway out.
  const removable = Boolean(block.repository && block.file?.valid);
  const leaving = removable ? names.slice(inFile.length) : [];
  const properties = (c: Record<string, unknown> | undefined): string[] => {
    if (!c) return [t("project.component.notInFile")];
    const lines: string[] = [];
    const kind = word(c.kind);
    if (kind) lines.push(["service", "job", "static"].includes(kind) ? t(`project.component.kind.${kind}` as TextKey) : kind);
    if (word(c.stack)) lines.push(t("project.component.stack", { stack: word(c.stack), version: word(c.version) }).trim());
    if (word(c.path)) lines.push(t("project.component.path", { path: word(c.path) }));
    const address = word(c.address);
    if (address) lines.push(["main", "path", "host", "none"].includes(address) ? t(`project.component.address.${address}` as TextKey) : address);
    if (c.database === "project") lines.push(t("project.component.database"));
    if (c.public === true) lines.push(t("project.component.public"));
    if (kind === "job") lines.push(word(c.schedule) ? t("environment.detail.schedule", { value: word(c.schedule) }) : t("project.component.onDemand"));
    return lines;
  };
  const version = (versions: string[]) =>
    versions.length === 0 ? t("version.none") : versions.length === 1 ? versions[0] : t("version.mixed", { count: versions.length });
  const moment = (value: unknown) => {
    const when = new Date(word(value));
    return word(value) && !Number.isNaN(when.getTime()) ? new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" }).format(when) : "";
  };
  // One component in one environment: the sign of its status, its version
  // and, for a job, how its last run went.
  const cell = (r: Row, name: string): ReactNode =>
    inCloud(r, () => {
      const resources: Resource[] = r.box?.components?.find((c) => c.name === name)?.resources ?? [];
      if (resources.length === 0) return absent;
      const runs = resources.flatMap((x) => {
        const f = record(x.fields);
        if (word(f.lastResult)) return [t("environment.detail.lastResult", { value: word(f.lastResult) })];
        if (x.kind === "job" && moment(f.lastRun)) return [t("environment.detail.lastRun", { value: moment(f.lastRun) })];
        return [];
      });
      return (
        <>
          {summary(counted(resources))}
          <span className="project-version">{version(versionsOf(resources))}</span>
          {runs.map((line) => (
            <span key={line} className="project-small">
              {line}
            </span>
          ))}
        </>
      );
    });

  const pairs = configuration(content);
  const visibility = word(record(content.repo).visibility);

  return (
    <main className="project">
      <div className="promote-heading">
        <h1>{block.displayName}</h1>
        {removable && (
          <div className="promote-buttons">
            <a className="automation-button automation-tonal" href={removeProjectPath(block.name)} aria-label={t("remove.title", { name: block.name })}>
              {t("remove")}
            </a>
            {block.phase === "incubation" && block.rows.some((r) => r.said) && (
              <a className="automation-button" href={launchPath(block.name)} aria-label={t("launch.title", { name: block.name })}>
                {t("launch")}
              </a>
            )}
          </div>
        )}
      </div>
      <p className="project-chips">
        <span>{block.name}</span>
        {block.phase && <span>{t(`overview.phase.${block.phase}`)}</span>}
        {block.test && <span className="project-test">{t("project.test")}</span>}
      </p>
      <p className="project-note">
        {block.repository ? (
          <>
            {t("overview.repository")}{" "}
            <a href={block.repository.link} target="_blank" rel="noreferrer">{`${block.repository.owner}/${block.repository.name}`}</a>
            {(visibility === "private" || visibility === "public") && <> · {t(`project.visibility.${visibility}`)}</>}
            {" · "}
            {block.file?.valid ? (
              t("overview.file.valid")
            ) : (
              <>
                <Sign kind="attention" />
                {t("overview.file.invalid", { count: (block.file?.problems ?? []).length })}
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
      {unread(cloud.state, "gcp")}

      {attention.length + leaving.length > 0 && (
        <section aria-labelledby="project-attention">
          <h2 id="project-attention">{t("overview.attention")}</h2>
          <ul className="project-attention">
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
            {leaving.map((name) => (
              <li key={`leaving ${name}`}>
                <Sign kind="attention" />
                {t("remove.component.left", { name })} <span>{t("remove.component.goesOn")}</span>{" "}
                <a href={removeComponentPath(block.name, name)}>{t("remove.finish")}</a>
              </li>
            ))}
          </ul>
        </section>
      )}

      <section aria-labelledby="project-table">
        <h2 id="project-table">{t("project.table")}</h2>
        {columns.length === 0 ? (
          <p className="project-note">{t("overview.environments.none")}</p>
        ) : (
          <div className="project-scroll" role="group" aria-label={t("overview.environments.of", { project: block.displayName })} tabIndex={0}>
            <table>
              <thead>
                <tr>
                  <td />
                  {columns.map((r) => (
                    <th key={r.name} scope="col">
                      <a href={environmentPath(block.name, r.name)}>{r.name}</a>
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {upper.map(([name, value]) => (
                  <tr key={name}>
                    <th scope="row">{name}</th>
                    {columns.map((r) => (
                      <td key={r.name}>{value(r)}</td>
                    ))}
                  </tr>
                ))}
              </tbody>
              <tbody>
                <tr className="project-band">
                  <th scope="rowgroup" colSpan={columns.length + 1}>
                    {t("environment.components")}
                  </th>
                </tr>
                {names.length === 0 && (
                  <tr>
                    <td colSpan={columns.length + 1}>{t("project.components.none")}</td>
                  </tr>
                )}
                {names.map((name) => (
                  <tr key={name}>
                    <th scope="row">
                      {name}
                      {properties(inFile.find((c) => word(c.name) === name)).map((line) => (
                        <span key={line} className="project-small">
                          {line}
                        </span>
                      ))}
                      {removable && !leaving.includes(name) && (
                        <div className="project-actions">
                          <a className="project-remove" href={removeComponentPath(block.name, name)} aria-label={t("remove.title", { name })}>
                            {t("remove")}
                          </a>
                          <a className="project-remove" href={changeComponentPath(block.name, name)} aria-label={t("change.title", { name })}>
                            {t("change")}
                          </a>
                        </div>
                      )}
                    </th>
                    {columns.map((r) => (
                      <td key={r.name}>{cell(r, name)}</td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {block.repository && block.file?.valid && (
          <>
            <AddComponentBlock project={block.name} environments={block.rows.filter((r) => r.said).length} />
            <AddEnvironmentBlock project={block.name} environments={block.rows.filter((r) => r.said).length} />
          </>
        )}
      </section>

      {block.repository && block.file?.valid && (
        <AutomationPart project={block.name} owner={block.repository.owner} name={block.repository.name} turn={turn} />
      )}

      {block.file && (
        <section aria-labelledby="project-configuration">
          <h2 id="project-configuration">{t("project.configuration")}</h2>
          <p className="project-note">
            {t("project.configuration.about")}
            {block.file.link && (
              <>
                {" "}
                <a href={block.file.link} target="_blank" rel="noreferrer">
                  {t("overview.file.see")}
                </a>
              </>
            )}
          </p>
          {pairs.length > 0 && (
            <dl className="project-properties">
              {pairs.map(([name, value]) => (
                <div key={name}>
                  <dt>{name}</dt>
                  <dd>{value}</dd>
                </div>
              ))}
            </dl>
          )}
          <details className="project-file">
            <summary>{t("project.file.whole")}</summary>
            <pre>{JSON.stringify(block.file.content, null, 2)}</pre>
          </details>
        </section>
      )}
    </main>
  );
}
