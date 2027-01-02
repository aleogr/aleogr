import { useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { Before } from "./Before";
import { type Connection } from "./Connections";
import { EnvironmentFields, environmentFilled, newEnvironment, wrongEnvironment, type Env } from "./NewProject";
import { DOORS_API, aliasTo, PROJECTS_API, list, record, word, type ProjectsAnswer, type DoorsAnswer } from "./Overview";
import { useRead, type Stopped } from "./readings";
import { usePlan, useStart } from "./starting";
import { WhyNot } from "./WhyNot";
import "./resource.css";
import "./newproject.css";
import "./automation.css";

// One more environment in a project that exists (docs/layout.md, "Add
// environment"): the dashed block, and the screen with the form and then
// the proposal, before its task starts. The environment is only written in
// the project file, by a pull request.
const KIND = "add environment";
// What was shown is kept in the browser while the access is raised at the
// vendor: the task that starts is the one that was shown.
export const ADD_ENVIRONMENT_KEY = "aleogr.addEnvironment";

// Not under /console/projects/<project>/: there, the next name is an environment.
export const addEnvironmentPath = (project: string) => `/console/add-environment/${encodeURIComponent(project)}`;
const projectPath = (project: string) => `/console/projects/${encodeURIComponent(project)}`;

// What the screen was asked for: /console/add-environment/loja.
export function addEnvironmentAsked(path: string): { project: string } | null {
  const found = /^\/console\/add-environment\/([^/]+)$/.exec(path);
  if (!found) return null;
  try {
    return { project: decodeURIComponent(found[1]) };
  } catch {
    return null;
  }
}

// The dashed block: it leads to the screen that adds an environment. It is
// always there, except when the file has none left: the project is on its
// way out (docs/layout.md, "Removing").
export function AddEnvironmentBlock({ project, environments }: { project: string; environments: number }) {
  const { t } = useI18n();
  if (environments === 0) return null;
  return (
    <a className="new-dashed project-add" id="project-add" href={addEnvironmentPath(project)}>
      {"+ "}
      {t("project.add")}
    </a>
  );
}

// The environment a kept task was about, when it is of this project.
function described(body: string | null, project: string): Env | null {
  try {
    const input = record(record(JSON.parse(body ?? "null")).input);
    if (input.project !== project || !word(input.environment)) return null;
    const from = word(input.from);
    return { name: word(input.environment), region: word(input.region), source: from ? "promoted" : "latest", from, confirm: input.confirm === true, alias: input.alias === true };
  } catch {
    return null;
  }
}

// The form, and then the screen before the task starts: what it will write,
// where, at what cost, and with which access. Nothing happens before Start.
export function AddEnvironment({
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
  const doors = useRead<DoorsAnswer>(DOORS_API, turn);
  const away = doors.state === "read" ? aliasTo(doors.answer.doors ?? [], project) : "";
  const { start, busy, failed, before } = useStart({ storage: ADD_ENVIRONMENT_KEY, back: addEnvironmentPath(project), vendor: "github", search, leave });
  // Back from the vendor, what shows is what was shown before leaving.
  const [was] = useState(() => described(before, project));
  const [typed, setTyped] = useState<Env | null>(was);
  const [next, setNext] = useState(was !== null);

  const found =
    projects.state === "read" ? (projects.answer.projects ?? []).find((p) => p.file.valid && word(record(p.file.content).name) === project) : undefined;
  const content = record(found?.file.content);
  const environments = list(content.environments).map(record);
  const names = environments.map((e) => word(e.name));
  const env = typed ?? newEnvironment(environments.map((e) => ({ name: word(e.name), latest: word(record(e.versions).source) === "latest" })));
  const database = !!content.database;
  const aliasOf = word(environments.find((e) => e.alias === true)?.name);
  const wrong = wrongEnvironment(env.name, {
    project,
    components: list(content.components).map((c) => word(record(c).name)),
    tenants: environments.flatMap((e) => list(e.tenants).map((n) => word(record(n).name))),
    environments: names,
  });
  const ready = !wrong && environmentFilled(env, database) && !(env.alias && aliasOf);

  const open = !!found && names.length > 0;
  const body =
    open && next
      ? JSON.stringify({
          kind: KIND,
          input: {
            owner: found.repository.owner,
            name: found.repository.name,
            project,
            environment: env.name,
            region: env.region.trim(),
            from: env.source === "promoted" ? env.from : "",
            confirm: env.source === "promoted" && env.confirm,
            alias: env.alias,
          },
        })
      : "";
  const planned = usePlan(body);
  const plan = body && planned.state === "read" ? planned.plan : null;

  let note: { text: string; alert?: boolean } | null = null;
  if (projects.state === "reading") note = { text: t("overview.reading") };
  else if (projects.state !== "read")
    note = { text: t(`overview.unread.${projects.state as "failed" | Stopped}` as TextKey, { vendor: t("connections.vendor.github") }), alert: true };
  else if (!found) note = { text: t("automation.before.none"), alert: true };
  else if (names.length === 0) note = { text: t("environment.add.leaving") };
  else if (!next) note = null;
  else if (planned.state === "asking") note = { text: t("overview.reading") };
  else if (planned.state === "unread") note = { text: t("starting.plan.unread"), alert: true };
  else if (planned.state === "refused") note = { text: `${t("starting.failed.invalid")} ${planned.detail}`, alert: true };

  const title = next ? t("environment.add.title", { name: env.name }) : t("project.add");
  return (
    <main className="resource new">
      <div className="new-title">
        <h1>{title}</h1>
      </div>
      <p className="resource-note">{found ? `${project} · ${found.repository.owner}/${found.repository.name}` : project}</p>
      <form
        className="new-body"
        aria-label={title}
        noValidate
        onSubmit={(e) => {
          e.preventDefault();
          if (plan) start(body);
          else if (!next && ready) {
            setTyped(env);
            setNext(true);
          }
        }}
      >
        <p className="new-about">{t("environment.add.about")}</p>
        {note && (
          <p className={note.alert ? "new-refused" : "resource-note"} role={note.alert ? "alert" : undefined}>
            {note.text}
          </p>
        )}
        {open && !next && (
          <>
            <EnvironmentFields
              project={project}
              value={env}
              others={names}
              wrong={wrong}
              database={database}
              aliasOf={aliasOf}
              aliasTo={away}
              onChange={(change) => setTyped({ ...env, ...change })}
            />
            <p className="new-not">{t(database ? "environment.add.closed.database" : "environment.add.closed")}</p>
          </>
        )}
        {plan && (
          <>
            <Before plan={plan} connections={connections} />
            <p className="new-not">{t("environment.add.not")}</p>
          </>
        )}
        {failed && (
          <p className="new-refused" role="alert">
            <WhyNot failed={failed} vendor="github" />
          </p>
        )}
        <div className="automation-actions">
          {plan && (
            <button type="submit" className="automation-button" disabled={busy}>
              {t("automation.start")}
            </button>
          )}
          {open && !next && (
            <button type="submit" className="automation-button" disabled={!ready}>
              {t("promote.next")}
            </button>
          )}
          {open && next && (
            <button type="button" className="automation-button automation-tonal" disabled={busy} onClick={() => setNext(false)}>
              {t("new.back")}
            </button>
          )}
          <a className="automation-button automation-tonal" href={projectPath(project)}>
            {t(open ? "automation.cancel" : "automation.back")}
          </a>
        </div>
      </form>
    </main>
  );
}
