import { useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import type { Connection } from "./Connections";
import { Field, REGION, Row, Switch } from "./NewProject";
import { CLOUD_API, DOMAIN, PROJECTS_API, list, projectName, record, word, type CloudAnswer, type ProjectsAnswer } from "./Overview";
import { Screen } from "./PlatformTasks";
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
  if (prd) return <Parts project={project} under={under} prd={prd} database={database} turn={turn} />;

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

// Where the launch is: each part, and how it is now.
function Parts({ project, under, prd, database, turn }: { project: string; under: string; prd: Record<string, unknown>; database: boolean; turn: number }) {
  const { t } = useI18n();
  const cloud = useRead<CloudAnswer>(CLOUD_API, turn);
  const inCloud = cloud.state === "read" && !!(cloud.answer.projects ?? []).find((p) => p.name === project)?.environments?.some((e) => e.name === PRD);
  const second =
    cloud.state === "reading"
      ? t("overview.reading")
      : cloud.state !== "read"
        ? t(`overview.unread.${cloud.state as "failed" | Stopped}` as TextKey, { vendor: t("connections.vendor.gcp") })
        : t(inCloud ? "launch.done" : "launch.notYet");
  const parts: [string, string][] = [
    [t("launch.part.1"), t("launch.done")],
    [t(database ? "launch.part.2.database" : "launch.part.2"), second],
    [t("launch.part.3", { from: word(record(prd.versions).from) }), t("launch.waits")],
    [t("launch.part.4", { domain: word(record(prd.address).domain) }), t("launch.waits")],
    [t("launch.part.5"), t("launch.waits")],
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
            </tr>
          </thead>
          <tbody>
            {parts.map(([part, now]) => (
              <tr key={part}>
                <td>{part}</td>
                <td className="new-where" data-title={t("new.column.now")}>
                  {now}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        <p className="new-not">{t("launch.parts.coming")}</p>
        <div className="automation-actions">
          <a className="automation-button automation-tonal" href={projectPath(project)}>
            {t("remove.back")}
          </a>
        </div>
      </section>
    </main>
  );
}
