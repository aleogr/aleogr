import { useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import type { Connection } from "./Connections";
import { Switch } from "./NewProject";
import { PROJECTS_API, environmentPath, projectName, record, word, type ProjectsAnswer } from "./Overview";
import { Screen } from "./PlatformTasks";
import { useRead, type Stopped } from "./readings";
import { usePlan, useStart } from "./starting";

// "Apply the change" (docs/layout.md, "Changing"): after a change of the
// project file is merged, the page that shows what will be done in the cloud
// for an environment to be as the file says, and its cost. The service
// compares the file with the cloud; what it finds is sent back as it was
// shown, and the task compares again.
const KIND = "apply change";
export const APPLY_KEY = "aleogr.applyChange";
export const CHANGES_API = "/api/changes";

export const applyPath = (project: string, environment: string) => `${environmentPath(project, environment)}/apply`;
export const changesApi = (repository: { owner: string; name: string }, project: string, environment: string) =>
  `${CHANGES_API}?${new URLSearchParams({ owner: repository.owner, name: repository.name, project, environment })}`;

// What the page was asked for: /console/projects/loja/uat/apply.
export function applyAsked(path: string): { project: string; environment: string } | null {
  const found = /^\/console\/projects\/([^/]+)\/([^/]+)\/apply$/.exec(path);
  if (!found) return null;
  try {
    return { project: decodeURIComponent(found[1]), environment: decodeURIComponent(found[2]) };
  } catch {
    return null;
  }
}

type Change = { what: string; component: string; now?: string; after?: string };
export type ChangesAnswer = { has?: { box?: string; changes?: Change[] } };

// What differs, in a few words each. What a component that is not there yet
// needs goes with it, and is not said apart.
export function differences(t: (key: TextKey, values?: Record<string, string | number>) => string, changes: Change[]): string[] {
  const made = changes.filter((c) => c.what === "program").map((c) => c.component);
  return changes
    .filter((c) => c.what === "program" || !made.includes(c.component))
    .map((c) => t((c.what === "program" ? "apply.program" : `apply.${c.what}.${c.after ? "in" : "out"}`) as TextKey, { name: c.component }));
}

export function ApplyChange({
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
  const found = projects.state === "read" ? (projects.answer.projects ?? []).find((p) => p.file.valid && projectName(p) === project) : undefined;
  const changes = useRead<ChangesAnswer>(found ? changesApi(found.repository, project, environment) : "", turn);
  const { start, busy, failed, before } = useStart({ storage: APPLY_KEY, back: applyPath(project, environment), vendor: "gcp", search, leave });
  const [seen, setSeen] = useState(false);
  const has = changes.state === "read" ? changes.answer.has : undefined;

  const unread = (state: string, vendor: "github" | "gcp"): { text: string; alert?: boolean } | null =>
    state === "reading"
      ? { text: t("overview.reading") }
      : state === "read"
        ? null
        : { text: t(`overview.unread.${state as "failed" | Stopped}` as TextKey, { vendor: t(`connections.vendor.${vendor}`) }), alert: true };
  // On the way back from the vendor, what was shown is what starts.
  const note = before
    ? null
    : (unread(projects.state, "github") ??
      (!found ? { text: t("remove.tenant.file"), alert: true } : null) ??
      (changes.state === "failed" && changes.said ? { text: t("apply.unread", { why: changes.said }), alert: true } : null) ??
      unread(changes.state, "gcp") ??
      (!has?.box ? { text: t("apply.absent", { environment }), alert: true } : null) ??
      (!has?.changes?.length ? { text: t("apply.nothing", { environment }) } : null));
  const body = before ?? (note ? "" : JSON.stringify({ kind: KIND, input: { owner: found?.repository.owner, name: found?.repository.name, project, environment, has } }));
  const planned = usePlan(body);
  // Said only when something the cloud has is taken out. On the way back from
  // the vendor, what was shown is read from what starts.
  const leaves = ((before ? (JSON.parse(before) as { input?: ChangesAnswer }).input?.has : has)?.changes ?? []).some((c) => c.what !== "program" && !c.after);
  // Something in the plan is charged: Start waits for the cost to be seen.
  const costs = planned.state === "read" && planned.plan.before.some((line) => (line.cost ?? "") !== "");

  return (
    <Screen
      title={t("apply.title", { environment })}
      under={[word(record(found?.file.content).displayName) || project, t("connections.vendor.gcp")].join(" · ")}
      about={t("apply.about")}
      note={note}
      planned={planned}
      connections={connections}
      not={leaves ? t("apply.not") : null}
      failed={failed}
      ready={!costs || seen}
      busy={busy}
      onStart={() => start(body)}
      back={environmentPath(project, environment)}
      backText="initialize.back"
    >
      {costs && (
        <div className="new-switches">
          <Switch name={t("initialize.seen")} about={t("initialize.seen.about")} on={seen} onChange={setSeen} />
        </div>
      )}
    </Screen>
  );
}
