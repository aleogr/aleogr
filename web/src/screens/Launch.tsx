import { useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import type { Connection } from "./Connections";
import { Field, REGION, Row, Switch } from "./NewProject";
import { CLOUD_API, DOMAIN, DOORS_API, PROJECTS_API, doorOf, environmentPath, list, projectName, record, word, type CloudAnswer, type DoorsAnswer, type ProjectsAnswer } from "./Overview";
import { initializePath } from "./Initialize";
import { openPath } from "./OpenAddress";
import { ownAddressPath } from "./OwnAddress";
import { Screen } from "./PlatformTasks";
import { promotable, promotePath } from "./Promote";
import { useRead, type Stopped } from "./readings";
import { usePlan, useSettled, useStart } from "./starting";

// "Launch" (docs/layout.md, "Launching"): prd, open to anyone on the
// project's own domain, in five parts. Without prd in the project file the
// page is the form of the first part; with it, where the launch is.
const KIND = "launch";
const KEY = "aleogr.launch";
const PRD = "prd";
const MOST = [1, 2, 3];
export const DOMAINS_API = "/api/domains";
type DomainsAnswer = { domains?: { name: string; active: boolean }[] };

// Not under /console/projects/<project>/: there, the next name is an environment.
export const launchPath = (project: string) => `/console/launch/${encodeURIComponent(project)}`;
const projectPath = (project: string) => `/console/projects/${encodeURIComponent(project)}`;

// What the page was asked for: /console/launch/loja.
export function launchAsked(path: string): string | null {
  const found = /^\/console\/launch\/([^/]+)$/.exec(path);
  if (!found) return null;
  try {
    return decodeURIComponent(found[1]);
  } catch {
    return null;
  }
}

type Asked = { domain: string; region: string; from: string; instances: number };

// What a kept task asked for this project, as the form holds it.
function kept(body: string | null, project: string): Partial<Asked> {
  try {
    const input = record(record(JSON.parse(body ?? "null")).input);
    if (input.project !== project) return {};
    return { domain: word(input.domain), region: word(input.region), from: word(input.from), instances: Number(input.instances) || 1 };
  } catch {
    return {};
  }
}

export function Launch({
  project,
  connections,
  search = "",
  turn = 0,
  leave = (to: string) => window.location.assign(to),
}: {
  project: string;
  connections: Connection[] | null;
  search?: string;
  turn?: number;
  leave?: (to: string) => void;
}) {
  const { t } = useI18n();
  const projects = useRead<ProjectsAnswer>(PROJECTS_API, turn);
  const domains = useRead<DomainsAnswer>(DOMAINS_API, turn);
  const { start, busy, failed, before } = useStart({ storage: KEY, back: launchPath(project), vendor: "github", search, leave });
  const [asked, setAsked] = useState<Asked>(() => ({ domain: "", region: REGION, from: "", instances: 1, ...kept(before, project) }));
  const [seen, setSeen] = useState(before !== null);
  const change = (part: Partial<Asked>) => {
    setAsked({ ...asked, ...part });
    // Another choice is another cost: it has to be seen again.
    setSeen(false);
  };

  const found = projects.state === "read" ? (projects.answer.projects ?? []).find((p) => p.file.valid && projectName(p) === project) : undefined;
  const content = record(found?.file.content);
  const environments = list(content.environments).map(record);
  const prd = environments.find((e) => word(e.name) === PRD);
  const database = !!content.database;
  // A static site is a service too (decision 57).
  const services = list(content.components)
    .map(record)
    .filter((c) => ["service", "static"].includes(word(c.kind)))
    .map((c) => word(c.name));
  const from = environments.find((e) => word(e.name) === asked.from);
  const newest = word(record(from?.versions).source) === "latest";
  const offered = domains.state === "read" ? (domains.answer.domains ?? []) : [];
  const filled = offered.some((d) => d.active && d.name === asked.domain) && !!from && asked.region.trim() !== "";

  const sent =
    found && !prd && environments.length > 0 && filled
      ? JSON.stringify({
          kind: KIND,
          input: {
            owner: found.repository.owner,
            name: found.repository.name,
            project,
            region: asked.region.trim(),
            from: asked.from,
            domain: asked.domain,
            instances: asked.instances,
            services,
            database,
          },
        })
      : "";
  const settled = useSettled(sent, 300);
  const planned = usePlan(settled);

  const under = [word(content.displayName) || project, found && `${found.repository.owner}/${found.repository.name}`].filter(Boolean).join(" · ");
  if (prd) return <Parts project={project} under={under} content={content} prd={prd} turn={turn} />;

  let note: { text: string; alert?: boolean } | null = null;
  if (projects.state === "reading") note = { text: t("overview.reading") };
  else if (projects.state !== "read")
    note = { text: t(`overview.unread.${projects.state as "failed" | Stopped}` as TextKey, { vendor: t("connections.vendor.github") }), alert: true };
  else if (!found) note = { text: t("automation.before.none"), alert: true };
  else if (environments.length === 0) note = { text: t("environment.add.leaving") };
  else if (domains.state === "reading") note = { text: t("overview.reading") };
  else if (domains.state === "refused") note = { text: t("launch.domain.refused"), alert: true };
  else if (domains.state !== "read") note = { text: t(`overview.unread.${domains.state}` as TextKey, { vendor: t("connections.vendor.cloudflare") }), alert: true };
  else if (offered.length === 0) note = { text: t("launch.domain.none"), alert: true };
  else if (!filled) note = { text: t("launch.missing") };

  return (
    <Screen
      title={t("launch.title", { name: project })}
      under={under}
      about={t("launch.about")}
      note={note}
      top={
        found &&
        environments.length > 0 && (
          <div className="new-card">
            <div className="new-card-body new-card-only">
              <Row label={t("new.environment.name")}>
                <span className="new-fixed">{PRD}</span>
              </Row>
              <Field label={t("launch.domain")}>
                <select value={asked.domain} onChange={(e) => change({ domain: e.target.value })}>
                  <option value="">{t("new.versions.choose")}</option>
                  {offered.map((d) => (
                    <option key={d.name} value={d.name} disabled={!d.active}>
                      {d.active ? d.name : t("launch.domain.pending", { domain: d.name })}
                    </option>
                  ))}
                </select>
              </Field>
              <Field label={t("new.region")} tip={t("new.region.tip")}>
                <input type="text" value={asked.region} spellCheck={false} onChange={(e) => change({ region: e.target.value })} />
              </Field>
              <Field
                label={t("new.versions.fromWhich")}
                note={newest && <span className="new-warning">{t("launch.nothingBetween", { from: asked.from })}</span>}
              >
                <select value={from ? asked.from : ""} onChange={(e) => change({ from: e.target.value })}>
                  <option value="">{t("new.versions.choose")}</option>
                  {environments.map((e) => (
                    <option key={word(e.name)} value={word(e.name)}>
                      {word(e.name)}
                    </option>
                  ))}
                </select>
              </Field>
              <Field label={t("launch.instances")}>
                <select value={asked.instances} onChange={(e) => change({ instances: Number(e.target.value) })}>
                  {MOST.map((n) => (
                    <option key={n} value={n}>
                      {t("launch.instances.each", { count: n })}
                    </option>
                  ))}
                </select>
              </Field>
              <Row label={t("launch.versions")}>
                <span className="new-fixed">{t("launch.versions.about")}</span>
              </Row>
              <Row label={`${project}.${DOMAIN}`}>
                <span className="new-fixed">{t("launch.alias", { domain: asked.domain || t("launch.domain.its") })}</span>
              </Row>
            </div>
          </div>
        )
      }
      planned={settled === sent ? planned : { state: "asking" }}
      connections={connections}
      agree={
        <div className="new-switches">
          <Switch name={t("launch.seen")} about={t("launch.seen.about")} on={seen} onChange={setSeen} />
        </div>
      }
      not={t(database ? "launch.not.database" : "launch.not")}
      failed={failed}
      vendor="github"
      ready={seen}
      busy={busy}
      onStart={() => start(sent)}
      back={projectPath(project)}
      backText="remove.back"
    />
  );
}

// Where the launch is: each part, how it is now, and its button, off while
// it waits for another. One that is done may still lead somewhere.
type Part = { text: string; now: string; todo: string; to?: string; done?: boolean };

function Parts({ project, under, content, prd, turn }: { project: string; under: string; content: Record<string, unknown>; prd: Record<string, unknown>; turn: number }) {
  const { t } = useI18n();
  const cloud = useRead<CloudAnswer>(CLOUD_API, turn);
  const there = cloud.state === "read" ? ((cloud.answer.projects ?? []).find((p) => p.name === project)?.environments ?? []) : [];
  const from = word(record(prd.versions).from);
  const here = there.find((e) => e.name === PRD);
  const lines = promotable(
    project,
    list(content.components),
    here,
    there.find((e) => e.name === from),
  );
  const database = !!content.database;
  const noDatabase = word(record(prd.database).instance) === "own" && list(content.components).some((c) => word(record(c).database) === "project");
  const unread =
    cloud.state === "reading"
      ? t("overview.reading")
      : cloud.state !== "read"
        ? t(`overview.unread.${cloud.state as "failed" | Stopped}` as TextKey, { vendor: t("connections.vendor.gcp") })
        : "";
  const made = !!here && lines.every((l) => l.made);
  const runs = made && lines.length > 0 && lines.every((l) => l.runs);
  const waits = t("launch.waits");
  const doors = useRead<DoorsAnswer>(DOORS_API, turn);
  const domain = word(record(prd.address).domain);
  const door = doors.state === "read" ? doorOf(doors.answer.doors ?? [], project, PRD, domain) : undefined;
  const stands = !!door;
  const open = door?.closed === false;

  const second = (): Omit<Part, "text" | "todo"> => {
    if (unread) return { now: unread };
    if (made) return { now: t("launch.done"), done: true };
    if (noDatabase) return { now: t("launch.noDatabase") };
    return { now: t(here ? "launch.partial" : "launch.ready"), to: initializePath(project, PRD) };
  };
  const third = (): Omit<Part, "text" | "todo"> => {
    if (!made) return { now: waits };
    if (runs) return { now: t("launch.done.version", { version: [...new Set(lines.map((l) => l.here))].filter(Boolean).join(", ") || t("version.none") }), done: true };
    if (!lines.some((l) => l.able)) return { now: t("launch.noVersion", { from }) };
    return { now: t("launch.ready"), to: promotePath(project, PRD) };
  };
  const fourth = (): Omit<Part, "text"> => {
    const todo = t("launch.address");
    if (!runs) return { now: waits, todo };
    if (doors.state === "reading") return { now: t("overview.reading"), todo };
    if (doors.state !== "read") return { now: t(`overview.unread.${doors.state as "failed" | Stopped}` as TextKey, { vendor: t("connections.vendor.cloudflare") }), todo };
    if (open) return { now: t("launch.done"), todo, done: true };
    if (stands) return { now: t("launch.done.closed"), todo: t("launch.guests"), to: environmentPath(project, PRD), done: true };
    return { now: t("launch.ready"), todo, to: ownAddressPath(project) };
  };
  const parts: Part[] = [
    { text: t("launch.part.1"), now: t("launch.done"), todo: "", done: true },
    { text: t(database ? "launch.part.2.database" : "launch.part.2"), todo: t("environment.initialize"), ...second() },
    { text: t("launch.part.3", { from }), todo: t("promote.title", { from }), ...third() },
    { text: t("launch.part.4", { domain }), ...fourth() },
    {
      text: t("launch.part.5"),
      todo: t("launch.open"),
      ...(open ? { now: t("launch.done.open", { domain }), done: true } : runs && stands ? { now: t("launch.ready"), to: openPath(project, PRD) } : { now: waits }),
    },
  ];
  return (
    <main className="resource new">
      <div className="new-title">
        <h1>{t("launch.title", { name: project })}</h1>
      </div>
      <p className="resource-note">{under}</p>
      <section className="new-body" aria-label={t("launch.title", { name: project })}>
        <p className="new-about">{t("launch.parts.about")}</p>
        <h3 id="launch-parts">{t("launch.parts")}</h3>
        <table className="new-table new-leaves" aria-labelledby="launch-parts">
          <thead>
            <tr>
              <th scope="col">{t("launch.part")}</th>
              <th scope="col">{t("new.column.now")}</th>
              <th scope="col">{t("launch.todo")}</th>
            </tr>
          </thead>
          <tbody>
            {parts.map((part) => (
              <tr key={part.text}>
                <td>{part.text}</td>
                <td className="new-where" data-title={t("new.column.now")}>
                  {part.now}
                </td>
                <td className={part.done && !part.to ? "launch-todo launch-none" : "launch-todo"}>
                  {part.to ? (
                    <a className={part.done ? "automation-button automation-tonal" : "automation-button"} href={part.to}>
                      {part.todo}
                    </a>
                  ) : part.done ? (
                    "—"
                  ) : (
                    <button type="button" className="automation-button automation-tonal" disabled>
                      {part.todo}
                    </button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        <div className="automation-actions">
          <a className="automation-button automation-tonal" href={projectPath(project)}>
            {t("remove.back")}
          </a>
        </div>
      </section>
    </main>
  );
}
