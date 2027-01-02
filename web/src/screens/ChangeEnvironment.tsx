import { useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import type { Connection } from "./Connections";
import { EnvironmentVersions, Row, type Env } from "./NewProject";
import { PROJECTS_API, environmentPath, list, projectName, record, word, type ProjectsAnswer } from "./Overview";
import { Screen } from "./PlatformTasks";
import { useRead, type Stopped } from "./readings";
import { usePlan, useStart } from "./starting";

// "Change" of an environment (docs/layout.md, "Changing"): the form it was
// made with, filled in, and under it what changes and what the task will do.
// The change is only written in the project file, by a pull request.
const KIND = "change environment";
export const CHANGE_ENVIRONMENT_KEY = "aleogr.changeEnvironment";

export const changeEnvironmentPath = (project: string, environment: string) => `${environmentPath(project, environment)}/change`;

// What the page was asked for: /console/projects/loja/uat/change.
export function changeEnvironmentAsked(path: string): { project: string; environment: string } | null {
  const found = /^\/console\/projects\/([^/]+)\/([^/]+)\/change$/.exec(path);
  if (!found) return null;
  try {
    return { project: decodeURIComponent(found[1]), environment: decodeURIComponent(found[2]) };
  } catch {
    return null;
  }
}

// What of an environment can change, as the task takes it. Without "from" it
// always runs the newest version.
type Properties = { from: string; confirm: boolean; alias: boolean };
const propertiesOf = (e: Record<string, unknown>): Properties => {
  const from = word(e.from);
  return { from, confirm: from !== "" && e.confirm === true, alias: e.alias === true };
};

export function ChangeEnvironment({
  project,
  environment,
  connections,
  search = "",
  turn = 0,
  leave = (to: string) => window.location.assign(to),
}: {
  project: string;
  environment: string;
  connections: Connection[] | null;
  search?: string;
  turn?: number;
  leave?: (to: string) => void;
}) {
  const { t } = useI18n();
  const projects = useRead<ProjectsAnswer>(PROJECTS_API, turn);
  const back = changeEnvironmentPath(project, environment);
  const { start, busy, failed, before } = useStart({ storage: CHANGE_ENVIRONMENT_KEY, back, vendor: "github", search, leave });
  // Back from the vendor, the form shows what was asked before leaving.
  const [touched, setTouched] = useState<Partial<Env>>(() => asked(before, project, environment));

  const found = projects.state === "read" ? (projects.answer.projects ?? []).find((p) => p.file.valid && projectName(p) === project) : undefined;
  const content = record(found?.file.content);
  const environments = list(content.environments).map(record);
  const said = environments.find((e) => word(e.name) === environment);
  const was = propertiesOf({ ...record(said?.versions), alias: said?.alias });
  const form: Env = { name: environment, region: word(said?.region), source: was.from ? "promoted" : "latest", ...was, ...touched };
  const will = propertiesOf({ ...form, from: form.source === "promoted" ? form.from : "" });

  // The ones it may receive from: not itself, and not one whose versions
  // come, in the end, from it.
  const sources = new Map(environments.map((e) => [word(e.name), word(record(e.versions).from)]));
  const comesFromIt = (name: string) => {
    for (let at = name, n = 0; at && n <= sources.size; at = sources.get(at) ?? "", n++) if (at === environment) return true;
    return false;
  };
  const others = [...sources.keys()].filter((name) => !comesFromIt(name));
  const aliasOf = word(environments.find((e) => e.alias === true && word(e.name) !== environment)?.name);
  const right = (form.source === "latest" || others.includes(will.from)) && !(will.alias && aliasOf);

  const versions = (p: Properties) => (p.from ? t("new.versions.from", { from: p.from }) : t("new.versions.always"));
  const yes = (on: boolean) => t(on ? "change.yes" : "change.no");
  const alias = (on: boolean) => (on ? t("change.alias.here", { project, name: environment }) : t("change.alias.none"));
  const rows: [string, string, string][] = [];
  if (was.from !== will.from) rows.push([t("new.versions"), versions(was), versions(will)]);
  // Of one that always runs the newest version there is no yes to tell.
  if (was.confirm !== will.confirm && will.from) rows.push([t("new.versions.confirm"), yes(was.confirm), yes(will.confirm)]);
  if (was.alias !== will.alias) rows.push([t("new.alias"), alias(was.alias), alias(will.alias)]);

  let note: { text: string; alert?: boolean } | null = null;
  if (projects.state === "reading") note = { text: t("overview.reading") };
  else if (projects.state !== "read")
    note = { text: t(`overview.unread.${projects.state as "failed" | Stopped}` as TextKey, { vendor: t("connections.vendor.github") }), alert: true };
  else if (!found) note = { text: t("remove.tenant.file"), alert: true };
  else if (!said) note = { text: t("change.notThere", { name: environment }), alert: true };
  else if (!right) note = { text: t("change.missing") };
  else if (rows.length === 0) note = { text: t("change.nothing") };

  const body = note ? "" : JSON.stringify({ kind: KIND, input: { owner: found?.repository.owner, name: found?.repository.name, project, environment, was, will } });
  const planned = usePlan(body);

  return (
    <Screen
      title={t("change.title", { name: environment })}
      under={[word(content.displayName) || project, found && `${found.repository.owner}/${found.repository.name}`].filter(Boolean).join(" · ")}
      about={t("change.about")}
      note={note}
      top={
        said && (
          <>
            <div className="new-card">
              <div className="new-card-body new-card-only">
                <Row label={t("new.environment.name")}>
                  <span className="new-fixed">{environment}</span>
                </Row>
                <Row label={t("new.region")} tip={t("new.region.tip")}>
                  <span className="new-fixed">{form.region}</span>
                </Row>
                <EnvironmentVersions
                  project={project}
                  value={form}
                  others={others}
                  aliasOf={aliasOf}
                  onlyPromoted={environment === "prd"}
                  onChange={(change) => setTouched({ ...touched, ...change })}
                />
                {form.source === "promoted" && others.length === 0 && <p className="new-not">{t("change.noneToPromote", { name: environment })}</p>}
              </div>
            </div>
            <p className="new-not">{t("change.fixed")}</p>
            {right && rows.length > 0 && <Changes rows={rows} />}
          </>
        )
      }
      planned={planned}
      connections={connections}
      not={t("change.not")}
      failed={failed}
      vendor="github"
      ready
      busy={busy}
      onStart={() => start(body)}
      back={environmentPath(project, environment)}
      backText="remove.back"
    />
  );
}

// What changes: each property, as it is and as it will be.
function Changes({ rows }: { rows: [string, string, string][] }) {
  const { t } = useI18n();
  return (
    <section aria-labelledby="change-what">
      <h3 id="change-what">{t("change.what")}</h3>
      <table className="new-table new-leaves">
        <thead>
          <tr>
            <th scope="col">{t("change.column.property")}</th>
            <th scope="col">{t("change.column.now")}</th>
            <th scope="col">{t("change.column.after")}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map(([property, now, after]) => (
            <tr key={property}>
              <td>{property}</td>
              <td className="new-where" data-title={t("change.column.now")}>
                {now}
              </td>
              <td className="new-where" data-title={t("change.column.after")}>
                {after}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}

// What a kept task asked of this environment, as the form holds it.
function asked(body: string | null, project: string, environment: string): Partial<Env> {
  try {
    const input = record(record(JSON.parse(body ?? "null")).input);
    if (input.project !== project || input.environment !== environment) return {};
    const will = propertiesOf(record(input.will));
    return { ...will, source: will.from ? "promoted" : "latest" };
  } catch {
    return {};
  }
}
