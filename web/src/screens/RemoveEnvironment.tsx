import { useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import type { Connection } from "./Connections";
import { Field, Switch } from "./NewProject";
import { PROJECTS_API, environmentPath, list, projectName, projectPath, record, word, type ProjectsAnswer } from "./Overview";
import { Screen } from "./PlatformTasks";
import { useRead, type Stopped } from "./readings";
import { usePlan, useStart } from "./starting";

// "Remove" of an environment (docs/layout.md, "Removing"): it leaves the
// project file by a pull request and, once that is merged, the cloud. The
// page is one and the same; which step it shows is what the file says now.
// What is in the way is told at the first step, before anything changes.
const OUT_KIND = "take environment out";
const REMOVE_KIND = "remove environment";
export const ENVIRONMENT_OUT_KEY = "aleogr.environmentOut";
export const REMOVE_ENVIRONMENT_KEY = "aleogr.removeEnvironment";

export const removeEnvironmentPath = (project: string, environment: string) => `${environmentPath(project, environment)}/remove`;

// What the page was asked for: /console/projects/loja/uat/remove.
export function removeEnvironmentAsked(path: string): { project: string; environment: string } | null {
  const found = /^\/console\/projects\/([^/]+)\/([^/]+)\/remove$/.exec(path);
  if (!found) return null;
  try {
    return { project: decodeURIComponent(found[1]), environment: decodeURIComponent(found[2]) };
  } catch {
    return null;
  }
}

// What the environment has in the cloud, as the service tells it: sent back
// as it came, for the task to find the same.
export const environmentLeftApi = (project: string, environment: string) =>
  `/api/removals/environment?project=${encodeURIComponent(project)}&environment=${encodeURIComponent(environment)}`;
type Has = { box: string; stands: boolean; alias?: boolean; domain?: string; list: boolean; tenants: unknown[] };
type Way = { what: string; why: string; do?: string; link?: string; environment?: string };
type Left = { has: Has; way: Way[]; link: string; network: boolean; unseen: string[] };

export function RemoveEnvironment({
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
  // Once what was in the way is gone, the page is read again from itself.
  const [again, setAgain] = useState(0);
  const projects = useRead<ProjectsAnswer>(PROJECTS_API, turn + again);
  const left = useRead<Left>(environmentLeftApi(project, environment), turn + again);
  const back = removeEnvironmentPath(project, environment);
  const file = useStart({ storage: ENVIRONMENT_OUT_KEY, back, vendor: "github", search, leave });
  const gone = useStart({ storage: REMOVE_ENVIRONMENT_KEY, back, vendor: "gcp", search, leave });
  const [typed, setTyped] = useState("");
  const [seen, setSeen] = useState(false);

  const found = projects.state === "read" ? (projects.answer.projects ?? []).find((p) => p.file.valid && projectName(p) === project) : undefined;
  const content = record(found?.file.content);
  const environments = list(content.environments).map(record);
  const inFile = environments.some((e) => word(e.name) === environment);
  const step = file.before ? 1 : gone.before ? 2 : inFile ? 1 : 2;
  // On the way back from the vendor, what was shown is what starts.
  const returned = file.before ?? gone.before;
  const values = { name: environment };

  // The ones that take their versions from it, by the file, and then what
  // the cloud has in the way.
  const receivers = environments.filter((e) => word(record(e.versions).from) === environment).map((e) => word(e.name));
  const there = left.state === "read" ? left.answer : null;
  const way: Way[] = [
    ...receivers.map((name) => ({ what: t("remove.way.environment", { name }), why: t("remove.way.from", values), environment: name })),
    ...(there?.way ?? []).filter((w) => !w.environment || !receivers.includes(w.environment)),
  ];
  const none = !!there && !there.has.box && !there.has.stands && !there.has.alias && !there.has.domain && !there.has.list && (there.has.tenants ?? []).length === 0;

  type Note = { text: string; alert?: boolean } | null;
  const unread = (state: string, vendor: "github" | "gcp"): Note =>
    state === "reading"
      ? { text: t("overview.reading") }
      : state === "read"
        ? null
        : { text: t(`overview.unread.${state as "failed" | Stopped}` as TextKey, { vendor: t(`connections.vendor.${vendor}`) }), alert: true };
  const whyNot: Note = left.state === "failed" && left.said ? { text: t("remove.component.unread", { ...values, why: left.said }), alert: true } : null;
  const inTheWay: Note = way.length > 0 ? { text: t("remove.environment.way", values), alert: true } : null;
  const note: Note = returned
    ? null
    : (unread(projects.state, "github") ??
      (!found ? { text: t("remove.tenant.file"), alert: true } : null) ??
      whyNot ??
      unread(left.state, "gcp") ??
      inTheWay ??
      (step === 2 && none ? { text: t("remove.environment.none", values) } : null));
  const refused = !returned && note !== null && note === inTheWay;

  const input = { owner: found?.repository.owner, name: found?.repository.name, project, environment };
  const body = returned ?? (note ? "" : JSON.stringify(step === 1 ? { kind: OUT_KIND, input } : { kind: REMOVE_KIND, input: { ...input, has: there?.has } }));
  const planned = usePlan(body);
  const costs = planned.state === "read" && !!planned.plan.costNote;
  const now = step === 1 ? file : gone;
  const title = t("remove.title", values);

  return (
    <Screen
      title={title}
      under={[word(content.displayName) || project, found && `${found.repository.owner}/${found.repository.name}`].filter(Boolean).join(" · ")}
      about={
        // Until the readings end, which step it is is not known.
        note ? null : (
          <>
            <b>{t("remove.step", { step })}</b> {t(step === 1 ? "remove.environment.file.about" : "remove.environment.cloud.about", values)}
          </>
        )
      }
      note={note}
      after={refused && <InTheWay project={project} way={way} />}
      middle={
        step === 2 &&
        there?.has.box && (
          <section aria-labelledby="remove-in-box">
            <h3 id="remove-in-box">{t("remove.inBox")}</h3>
            <p className="new-not">
              {t("remove.inBox.nothing")} {there.network && `${t("remove.inBox.network")} `}
              {t("remove.inBox.unknown")} {there.unseen.length > 0 && `${t("remove.inBox.unseen", { what: there.unseen.join("; ") })} `}
              <a href={there.link} target="_blank" rel="noreferrer">
                {t("remove.inBox.see")}
              </a>
            </p>
          </section>
        )
      }
      agree={
        <div className="new-switches">
          <Switch name={t("remove.cost.seen")} about={t("remove.cost.seen.about")} on={seen} onChange={setSeen} />
        </div>
      }
      planned={planned}
      connections={connections}
      not={step === 1 ? t("remove.environment.file.not", values) : null}
      failed={now.failed}
      vendor={step === 1 ? "github" : "gcp"}
      ready={step === 1 || (typed.trim() === environment && (!costs || seen))}
      busy={now.busy}
      danger={step === 1 ? undefined : title}
      onStart={() => now.start(body)}
      onAgain={refused ? () => setAgain((n) => n + 1) : undefined}
      back={inFile || !none ? environmentPath(project, environment) : projectPath(project)}
      backText="remove.back"
    >
      {step === 2 && (
        <Field label={t("remove.type", values)}>
          <input type="text" autoComplete="off" autoCapitalize="none" spellCheck={false} value={typed} onChange={(e) => setTyped(e.target.value)} />
        </Field>
      )}
    </Screen>
  );
}

// What prevents the removal, one line each, with what to do about it.
function InTheWay({ project, way }: { project: string; way: Way[] }) {
  const { t } = useI18n();
  return (
    <section aria-labelledby="remove-way">
      <h3 id="remove-way">{t("remove.way")}</h3>
      <table className="new-table new-leaves">
        <thead>
          <tr>
            <th scope="col">{t("new.column.what")}</th>
            <th scope="col">{t("remove.column.why")}</th>
            <th scope="col">{t("remove.column.do")}</th>
          </tr>
        </thead>
        <tbody>
          {way.map((w) => (
            <tr key={w.what}>
              <td>{w.what}</td>
              <td className="new-where" data-title={t("remove.column.why")}>
                {w.why}
              </td>
              <td className="new-where" data-title={t("remove.column.do")}>
                {w.environment ? (
                  <a href={removeEnvironmentPath(project, w.environment)}>{t("remove.way.first", { name: w.environment })}</a>
                ) : w.link ? (
                  <a href={w.link} target="_blank" rel="noreferrer">
                    {t("remove.way.outside")}
                  </a>
                ) : (
                  w.do
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}
