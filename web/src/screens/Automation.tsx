import { useEffect, useRef, useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { Before, type Plan } from "./Before";
import { CONNECTIONS_API, backFrom, type Connection } from "./Connections";
import { PROJECTS_API, record, word, type ProjectsAnswer } from "./Overview";
import { Sign, useRead, type Stopped } from "./readings";
import { WhyNot } from "./WhyNot";
import { heldBy, type Failed, type Refusal } from "./starting";
import "./resource.css";
import "./newproject.css";
import "./automation.css";

// The automation of a project (docs/automation.md): the part of the Project
// screen that tells how it is in the repository, and the screen that shows
// the proposal before its task starts (docs/layout.md, "Before it starts").
const TASKS_PLAN_API = "/api/tasks/plan";
const TASKS_API = "/api/tasks";
const TASKS_PATH = "/console/tasks";
const KIND = "automation";
// What was shown is kept in the browser while the access is raised at the
// vendor: the task writes those files and no other.
export const PROPOSAL_KEY = "aleogr.automation";

export const automationApi = (owner: string, name: string) =>
  `/api/repositories/${encodeURIComponent(owner)}/${encodeURIComponent(name)}/automation`;
// Not under /console/projects/<project>/: there, the next name is an environment.
export const automationPath = (project: string) => `/console/automation/${encodeURIComponent(project)}`;
const projectPath = (project: string) => `/console/projects/${encodeURIComponent(project)}`;

// What the screen of a proposal was asked for: /console/automation/loja.
export function automationAsked(path: string): string | null {
  const found = /^\/console\/automation\/([^/]+)$/.exec(path);
  if (!found) return null;
  try {
    return decodeURIComponent(found[1]);
  } catch {
    return null;
  }
}

type State = "missing" | "present" | "current" | "behind";
type Piece = { key: "tests" | "container" | "component" | "publish"; environment?: string; component?: string; kind?: string; stack?: string; path: string; state: State; pinned?: string };
type Proposed = { branch: string; name?: string; link?: string; task?: string; at?: string };
export type AutomationAnswer = { pieces?: Piece[]; commit?: string; paths?: string[]; proposed?: Proposed; problem?: string; cloud?: boolean };

const short = (commit: string) => commit.slice(0, 7);

// The part of the Project screen: each piece, whether it is in the
// repository, and the way to propose what is not.
export function AutomationPart({ project, owner, name, turn = 0 }: { project: string; owner: string; name: string; turn?: number }) {
  const { t, language } = useI18n();
  const [again, setAgain] = useState(0);
  const read = useRead<AutomationAnswer>(automationApi(owner, name), turn + again);
  const heading = <h2 id="project-automation">{t("automation.title")}</h2>;
  if (read.state !== "read") {
    return (
      <section aria-labelledby="project-automation">
        {heading}
        <p className="project-note" role={read.state === "reading" ? undefined : "alert"}>
          {read.state === "reading"
            ? t("overview.reading")
            : t(`overview.unread.${read.state as "failed" | Stopped}` as TextKey, { vendor: t("connections.vendor.github") })}
          {read.state === "failed" && read.said ? `: ${read.said}` : null}
        </p>
        {read.state === "failed" && (
          <button type="button" className="new-text" onClick={() => setAgain((n) => n + 1)}>
            {t("automation.again")}
          </button>
        )}
      </section>
    );
  }
  const a = read.answer;
  if (a.problem) {
    return (
      <section aria-labelledby="project-automation">
        {heading}
        <p className="project-note">
          <Sign kind="attention" />
          {t("automation.problem")} {a.problem}
        </p>
      </section>
    );
  }
  const pieces = a.pieces ?? [];
  if (pieces.length === 0) {
    return (
      <section aria-labelledby="project-automation">
        {heading}
        <p className="project-note">{t("overview.unread.failed")}</p>
      </section>
    );
  }
  const commit = short(a.commit ?? "");
  const waiting = pieces.filter((p) => p.state === "missing" || p.state === "behind");
  const onlyBehind = waiting.length > 0 && waiting.every((p) => p.state === "behind");
  const when = (value: string) => new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" }).format(new Date(value));

  const about = (p: Piece) => {
    if (p.key === "tests") return [p.path, t("automation.piece.tests.about")];
    if (p.key === "container") return [p.path, t("automation.piece.container.about")];
    if (p.key === "publish") return [p.path, t("automation.piece.publish.about")];
    const kind = p.kind === "service" || p.kind === "job" || p.kind === "static" ? t(`project.component.kind.${p.kind}`) : (p.kind ?? "");
    return [kind, p.stack ?? "", p.path === "." ? "/" : `${p.path}/`].filter(Boolean);
  };
  const pinned = (p: Piece) => {
    if (p.key !== "tests" || (p.state !== "current" && p.state !== "behind")) return null;
    if (p.state === "current") return t("automation.pinned.current", { commit });
    return p.pinned ? t("automation.pinned.behind", { old: short(p.pinned), commit }) : t("automation.pinned.unknown", { commit });
  };

  return (
    <section aria-labelledby="project-automation">
      {heading}
      <div className="project-scroll automation">
        <table>
          <thead>
            <tr>
              <th scope="col">{t("automation.column.piece")}</th>
              <th scope="col">{t("automation.column.state")}</th>
            </tr>
          </thead>
          <tbody>
            {pieces.map((p) => (
              <tr key={`${p.key} ${p.component ?? p.environment ?? ""}`}>
                <th scope="row">
                  {p.key === "component"
                    ? t("automation.piece.component", { name: p.component ?? "" })
                    : p.key === "publish"
                      ? t("automation.piece.publish", { environment: p.environment ?? "" })
                      : t(`automation.piece.${p.key}`)}
                  <span className="project-small">{about(p).join(" · ")}</span>
                </th>
                <td>
                  <Sign kind={p.state === "missing" ? "absent" : p.state === "behind" ? "attention" : "fine"} />
                  {t(`automation.state.${p.state}`)}
                  {pinned(p) && <span className="project-small">{pinned(p)}</span>}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {a.cloud === false && <p className="project-small automation-cloud">{t("automation.cloud.unread")}</p>}
        <div className="automation-foot">
          {waiting.length === 0 ? (
            <p>{t("automation.foot.fine")}</p>
          ) : a.proposed ? (
            <>
              <p>
                {a.proposed.link && a.proposed.at ? (
                  <>
                    {t("automation.foot.proposed", { when: when(a.proposed.at) })}{" "}
                    <a href={a.proposed.link} target="_blank" rel="noreferrer">
                      {a.proposed.name || a.proposed.branch}
                    </a>
                    {"."}
                  </>
                ) : (
                  t("automation.foot.proposed.branch", { branch: a.proposed.branch })
                )}{" "}
                {t("automation.foot.waits")}
              </p>
              {a.proposed.task && (
                <a className="automation-button automation-tonal" href={`${TASKS_PATH}/${encodeURIComponent(a.proposed.task)}`}>
                  {t("automation.task.see")}
                </a>
              )}
            </>
          ) : (
            <>
              <p>{onlyBehind ? t("automation.foot.behind") : t("automation.foot.missing", { count: waiting.length, total: pieces.length })}</p>
              <a className="automation-button" href={automationPath(project)}>
                {t(onlyBehind ? "automation.propose.update" : "automation.propose")}
              </a>
            </>
          )}
        </div>
      </div>
    </section>
  );
}

type Planned = { state: "asking" | "unread" } | { state: "refused"; detail: string } | { state: "read"; plan: Plan };
type Kept = { project: string; sent: string };

const kept = (project: string): string | null => {
  try {
    const was = JSON.parse(sessionStorage.getItem(PROPOSAL_KEY) ?? "null") as Kept | null;
    return was && was.project === project && typeof was.sent === "string" ? was.sent : null;
  } catch {
    return null;
  }
};
const keep = (value: Kept | null) => {
  try {
    if (value) sessionStorage.setItem(PROPOSAL_KEY, JSON.stringify(value));
    else sessionStorage.removeItem(PROPOSAL_KEY);
  } catch {
    // Without it the access is raised and Start is pressed once more.
  }
};

// The screen before the task starts: what it will write, where, at what
// cost, and with which access. Nothing happens before Start.
export function ProposeAutomation({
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
  const found =
    projects.state === "read" ? (projects.answer.projects ?? []).find((p) => p.file.valid && word(record(p.file.content).name) === project) : undefined;
  const owner = found?.repository.owner ?? "";
  const name = found?.repository.name ?? "";
  const [read, setRead] = useState<{ state: "reading" | "failed" } | { state: "read"; answer: AutomationAnswer }>({ state: "reading" });
  const [planned, setPlanned] = useState<Planned>({ state: "asking" });
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState<Failed | null>(null);

  // Back from the vendor, what is started is what was shown before leaving.
  const back = useRef(backFrom(search));
  const before = useRef(back.current ? kept(project) : null);

  useEffect(() => {
    if (!owner) return;
    let current = true;
    setRead({ state: "reading" });
    fetch(automationApi(owner, name), { credentials: "same-origin" })
      .then((answer) => (answer.ok ? (answer.json() as Promise<AutomationAnswer>) : null))
      .then((answer) => current && setRead(answer ? { state: "read", answer } : { state: "failed" }))
      .catch(() => current && setRead({ state: "failed" }));
    return () => {
      current = false;
    };
  }, [owner, name, turn]);

  const paths = read.state === "read" ? (read.answer.paths ?? []) : [];
  const waits = read.state === "read" && !!read.answer.proposed;
  const sent = before.current ?? (paths.length > 0 && !waits ? JSON.stringify({ kind: KIND, input: { owner, name, project, paths } }) : "");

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
          .then((said: Refusal) => {
            if (answer.status === 201 && said.id) {
              keep(null);
              return leave(`${TASKS_PATH}/${encodeURIComponent(said.id)}`);
            }
            setBusy(false);
            if (answer.status === 409 && said.error === "needs write") {
              // The access goes up for this task; the vendor sends the
              // browser back here, and the task starts then.
              keep({ project, sent: body });
              return leave(`${CONNECTIONS_API}/github/raise?for=task&back=${encodeURIComponent(automationPath(project))}`);
            }
            if (answer.status === 409) return setFailed(heldBy(said) ?? { key: "automation.failed.connection", link: true });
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
  const reading = projects.state === "reading" || (!!owner && read.state === "reading" && !before.current);
  let note: { text: string; alert?: boolean } | null = null;
  if (reading) note = { text: t("overview.reading") };
  else if (projects.state !== "read")
    note = { text: t(`overview.unread.${projects.state as "failed" | Stopped}` as TextKey, { vendor: t("connections.vendor.github") }), alert: true };
  else if (!owner) note = { text: t("automation.before.none"), alert: true };
  else if (!sent && read.state === "failed") note = { text: t("overview.unread.failed"), alert: true };
  else if (!sent && read.state === "read" && read.answer.problem) note = { text: `${t("automation.problem")} ${read.answer.problem}`, alert: true };
  else if (!sent && waits) note = { text: t("automation.before.waiting") };
  else if (!sent) note = { text: t("automation.before.nothing") };
  else if (planned.state === "asking") note = { text: t("overview.reading") };
  else if (planned.state === "unread") note = { text: t("automation.plan.unread"), alert: true };
  else if (planned.state === "refused") note = { text: `${t("automation.failed.invalid")} ${planned.detail}`, alert: true };

  return (
    <main className="resource new">
      <div className="new-title">
        <h1>{t("automation.before.title")}</h1>
      </div>
      <p className="resource-note">{owner ? `${project} · ${owner}/${name}` : project}</p>
      <section className="new-body" aria-label={t("automation.before.title")}>
        <p className="new-about">{t("automation.before.about")}</p>
        {note && (
          <p className={note.alert ? "new-refused" : "resource-note"} role={note.alert ? "alert" : undefined}>
            {note.text}
          </p>
        )}
        {plan && (
          <>
            <Before plan={plan} connections={connections} />
            <p className="new-not">{t("automation.before.not")}</p>
          </>
        )}
        {failed && (
          <p className="new-refused" role="alert">
            <WhyNot failed={failed} vendor="github" />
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
