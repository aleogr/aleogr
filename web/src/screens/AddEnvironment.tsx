import { useEffect, useRef, useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { Before, type Plan } from "./Before";
import { CONNECTIONS_API, CONNECTIONS_PATH, backFrom, type Connection } from "./Connections";
import { PROJECTS_API, record, word, type ProjectsAnswer } from "./Overview";
import { useRead, type Stopped } from "./readings";
import "./resource.css";
import "./newproject.css";
import "./automation.css";

// One more environment in a project that exists (docs/layout.md, "Add
// environment"): the dashed block that offers the templates, and the screen
// that shows the proposal before its task starts. The environment is only
// written in the project file, by a pull request.
const TASKS_PLAN_API = "/api/tasks/plan";
const TASKS_API = "/api/tasks";
const TASKS_PATH = "/console/tasks";
const KIND = "add environment";
// What was shown is kept in the browser while the access is raised at the
// vendor: the task that starts is the one that was shown.
export const ADD_ENVIRONMENT_KEY = "aleogr.addEnvironment";
const TEMPLATES = ["dev", "uat"] as const;
type Template = (typeof TEMPLATES)[number];

// Not under /console/projects/<project>/: there, the next name is an environment.
// Without a template the screen picks the one that is left, or asks which.
export const addEnvironmentPath = (project: string, template?: string) =>
  `/console/add-environment/${encodeURIComponent(project)}${template ? `/${encodeURIComponent(template)}` : ""}`;
const projectPath = (project: string) => `/console/projects/${encodeURIComponent(project)}`;

// What the screen was asked for: /console/add-environment/loja, or
// /console/add-environment/loja/uat.
export function addEnvironmentAsked(path: string): { project: string; template?: Template } | null {
  const found = /^\/console\/add-environment\/([^/]+)(?:\/([^/]+))?$/.exec(path);
  if (!found) return null;
  try {
    const project = decodeURIComponent(found[1]);
    if (found[2] === undefined) return { project };
    const template = decodeURIComponent(found[2]);
    return (TEMPLATES as readonly string[]).includes(template) ? { project, template: template as Template } : null;
  } catch {
    return null;
  }
}

// The templates a project may still take: the ones it does not have. uat
// receives from an environment that always runs the newest version.
export function templatesLeft(environments: { name: string; latest: boolean }[]): Template[] {
  const has = (name: string) => environments.some((e) => e.name === name);
  return TEMPLATES.filter((name) => !has(name) && (name !== "uat" || environments.some((e) => e.latest)));
}

// The dashed block: it leads to the screen that adds an environment.
export function AddEnvironmentBlock({ project, left }: { project: string; left: Template[] }) {
  const { t } = useI18n();
  if (left.length === 0) return null;
  return (
    <a className="new-dashed project-add" id="project-add" href={addEnvironmentPath(project)}>
      {"+ "}
      {t("project.add")}
    </a>
  );
}

type Planned = { state: "asking" | "unread" } | { state: "refused"; detail: string } | { state: "read"; plan: Plan };
type Kept = { project: string; sent: string };

const kept = (project: string): string | null => {
  try {
    const was = JSON.parse(sessionStorage.getItem(ADD_ENVIRONMENT_KEY) ?? "null") as Kept | null;
    return was && was.project === project && typeof was.sent === "string" ? was.sent : null;
  } catch {
    return null;
  }
};
const keep = (value: Kept | null) => {
  try {
    if (value) sessionStorage.setItem(ADD_ENVIRONMENT_KEY, JSON.stringify(value));
    else sessionStorage.removeItem(ADD_ENVIRONMENT_KEY);
  } catch {
    // Without it the access is raised and Start is pressed once more.
  }
};

// The screen before the task starts: what it will write, where, at what
// cost, and with which access. Nothing happens before Start.
export function AddEnvironment({
  project,
  template: asked,
  connections,
  search = "",
  turn = 0,
  leave = (to: string) => window.location.assign(to),
}: {
  project: string;
  template?: Template;
  connections: Connection[] | null;
  search?: string;
  turn?: number;
  leave?: (to: string) => void;
}) {
  const { t } = useI18n();
  const projects = useRead<ProjectsAnswer>(PROJECTS_API, turn);
  const found =
    projects.state === "read" ? (projects.answer.projects ?? []).find((p) => p.file.valid && word(record(p.file.content).name) === project) : undefined;
  const owner = found?.repository.owner ?? "";
  const name = found?.repository.name ?? "";
  const environments = found
    ? ((record(found.file.content).environments as unknown[] | undefined) ?? []).map((e) => ({
        name: word(record(e).name),
        latest: word(record(record(e).versions).source) === "latest",
      }))
    : [];
  // With no template in the address: the only one left, or a choice.
  const left = templatesLeft(environments);
  const template = asked ?? (left.length === 1 ? left[0] : undefined);
  const there = !!template && environments.some((e) => e.name === template);
  const [planned, setPlanned] = useState<Planned>({ state: "asking" });
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState<{ key: TextKey; detail?: string; link?: boolean } | null>(null);

  // Back from the vendor, what is started is what was shown before leaving.
  const back = useRef(backFrom(search));
  const before = useRef(back.current ? kept(project) : null);
  const here = addEnvironmentPath(project, asked);
  const sent = before.current ?? (owner && template && !there ? JSON.stringify({ kind: KIND, input: { owner, name, project, template } }) : "");

  useEffect(() => {
    if (!sent) return;
    let current = true;
    setPlanned({ state: "asking" });
    fetch(TASKS_PLAN_API, { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: sent })
      .then((answer) =>
        Promise.resolve()
          .then(() => answer.json())
          .catch(() => ({}))
          .then((body: Plan & { detail?: string }) => {
            if (!current) return;
            if (answer.ok) setPlanned({ state: "read", plan: body });
            else if (answer.status === 400) setPlanned({ state: "refused", detail: body.detail ?? "" });
            else setPlanned({ state: "unread" });
          }),
      )
      .catch(() => current && setPlanned({ state: "unread" }));
    return () => {
      current = false;
    };
  }, [sent]);

  const start = (body: string) => {
    setBusy(true);
    setFailed(null);
    fetch(TASKS_API, { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body })
      .then((answer) =>
        Promise.resolve()
          .then(() => answer.json())
          .catch(() => ({}))
          .then((said: { id?: string; error?: string; detail?: string }) => {
            if (answer.status === 201 && said.id) {
              keep(null);
              return leave(`${TASKS_PATH}/${encodeURIComponent(said.id)}`);
            }
            setBusy(false);
            if (answer.status === 409 && said.error === "needs write") {
              // The access goes up for this task; the vendor sends the
              // browser back here, and the task starts then.
              keep({ project, sent: body });
              return leave(`${CONNECTIONS_API}/github/raise?for=task&back=${encodeURIComponent(here)}`);
            }
            if (answer.status === 409) return setFailed({ key: "automation.failed.connection", link: true });
            if (answer.status === 400) return setFailed({ key: "automation.failed.invalid", detail: said.detail });
            setFailed({ key: "automation.failed" });
          }),
      )
      .catch(() => {
        setBusy(false);
        setFailed({ key: "automation.failed" });
      });
  };

  // Back from the vendor: with the access raised the task starts; without
  // it the screen says so and nothing was written.
  const returned = useRef(false);
  useEffect(() => {
    if (returned.current || !back.current) return;
    returned.current = true;
    keep(null);
    if (back.current.vendor === "github" && back.current.how === "raised" && before.current) start(before.current);
    else setFailed({ key: back.current.how === "cancelled" ? "automation.failed.cancelled" : "automation.failed.raise" });
    // Once, on arriving.
  }, []);

  const plan = planned.state === "read" && sent ? planned.plan : null;
  let note: { text: string; alert?: boolean } | null = null;
  if (projects.state === "reading") note = { text: t("overview.reading") };
  else if (projects.state !== "read")
    note = { text: t(`overview.unread.${projects.state as "failed" | Stopped}` as TextKey, { vendor: t("connections.vendor.github") }), alert: true };
  else if (!owner) note = { text: t("automation.before.none"), alert: true };
  else if (!sent && there) note = { text: t("environment.add.there", { name: template ?? "" }) };
  else if (!sent && left.length === 0) note = { text: t("environment.add.none") };
  else if (!sent) note = null;
  else if (planned.state === "asking") note = { text: t("overview.reading") };
  else if (planned.state === "unread") note = { text: t("automation.plan.unread"), alert: true };
  else if (planned.state === "refused") note = { text: `${t("automation.failed.invalid")} ${planned.detail}`, alert: true };

  const title = template ? t("environment.add.title", { name: template }) : t("project.add");
  const choosing = projects.state === "read" && !!owner && !template && left.length > 1;
  return (
    <main className="resource new">
      <div className="new-title">
        <h1>{title}</h1>
      </div>
      <p className="resource-note">{owner ? `${project} · ${owner}/${name}` : project}</p>
      <section className="new-body" aria-label={title}>
        <p className="new-about">{t("environment.add.about")}</p>
        {note && (
          <p className={note.alert ? "new-refused" : "resource-note"} role={note.alert ? "alert" : undefined}>
            {note.text}
          </p>
        )}
        {choosing && (
          <div className="new-dashed new-templates" role="group" aria-label={t("new.environment.template")}>
            <span>{t("new.environment.template")}</span>
            {left.map((name) => (
              <a key={name} href={addEnvironmentPath(project, name)}>
                {t(`new.environment.${name}`)}
              </a>
            ))}
          </div>
        )}
        {plan && (
          <>
            <Before plan={plan} connections={connections} />
            <p className="new-not">{t("environment.add.not")}</p>
          </>
        )}
        {failed && (
          <p className="new-refused" role="alert">
            {t(failed.key)} {failed.detail}
            {failed.link && (
              <>
                {" "}
                <a href={CONNECTIONS_PATH}>{t("frame.warning.link")}</a>
              </>
            )}
          </p>
        )}
        <div className="automation-actions">
          {plan && (
            <button type="button" className="automation-button" disabled={busy} onClick={() => start(sent)}>
              {t("automation.start")}
            </button>
          )}
          <a className="automation-button automation-tonal" href={projectPath(project)}>
            {t(plan ? "automation.cancel" : "automation.back")}
          </a>
        </div>
      </section>
    </main>
  );
}
