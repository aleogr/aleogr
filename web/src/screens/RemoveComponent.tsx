import { useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import type { Connection } from "./Connections";
import { Field } from "./NewProject";
import { PROJECTS_API, list, projectName, projectPath, record, word, type ProjectsAnswer } from "./Overview";
import { Screen } from "./PlatformTasks";
import { useRead, type Stopped } from "./readings";
import { usePlan, useStart } from "./starting";

// "Remove" of a component (docs/layout.md, "Removing"): it leaves the
// project file by a pull request and, once that is merged, every
// environment at once. The page is one and the same; which step it shows is
// what the file says now.
const OUT_KIND = "take component out";
const REMOVE_KIND = "remove component";
export const COMPONENT_OUT_KEY = "aleogr.componentOut";
export const REMOVE_COMPONENT_KEY = "aleogr.removeComponent";

export const removeComponentPath = (project: string, component: string) => `${projectPath(project)}/component/${encodeURIComponent(component)}/remove`;

// What a component has in the cloud, as the service tells it: sent back as
// it came, for the task to find the same.
export const componentLeftApi = (project: string, component: string) =>
  `/api/removals/component?project=${encodeURIComponent(project)}&component=${encodeURIComponent(component)}`;
type Left = { has: unknown[] };

// What the page was asked for: /console/projects/loja/component/api/remove.
export function removeComponentAsked(path: string): { project: string; component: string } | null {
  const found = /^\/console\/projects\/([^/]+)\/component\/([^/]+)\/remove$/.exec(path);
  if (!found) return null;
  try {
    return { project: decodeURIComponent(found[1]), component: decodeURIComponent(found[2]) };
  } catch {
    return null;
  }
}

export function RemoveComponent({
  project,
  component,
  connections,
  search = "",
  turn = 0,
  leave = (to: string) => window.location.assign(to),
}: {
  project: string;
  component: string;
  connections: Connection[] | null;
  search?: string;
  turn?: number;
  leave?: (to: string) => void;
}) {
  const { t } = useI18n();
  const projects = useRead<ProjectsAnswer>(PROJECTS_API, turn);
  const back = removeComponentPath(project, component);
  const file = useStart({ storage: COMPONENT_OUT_KEY, back, vendor: "github", search, leave });
  const gone = useStart({ storage: REMOVE_COMPONENT_KEY, back, vendor: "gcp", search, leave });
  const [typed, setTyped] = useState("");

  const found = projects.state === "read" ? (projects.answer.projects ?? []).find((p) => p.file.valid && projectName(p) === project) : undefined;
  const content = record(found?.file.content);
  const components = list(content.components).map(record);
  const said = components.find((c) => word(c.name) === component);
  // Only these answer at the address of the environments.
  const reached = components.filter((c) => ["main", "path"].includes(word(c.address)));
  const step = file.before ? 1 : gone.before ? 2 : said ? 1 : 2;
  const left = useRead<Left>(found && !said ? componentLeftApi(project, component) : "", turn);
  // On the way back from the vendor, what was shown is what starts.
  const returned = file.before ?? gone.before;

  type Note = { text: string; alert?: boolean } | null;
  const unread = (state: string, vendor: "github" | "gcp"): Note =>
    state === "reading"
      ? { text: t("overview.reading") }
      : state === "read"
        ? null
        : { text: t(`overview.unread.${state as "failed" | Stopped}` as TextKey, { vendor: t(`connections.vendor.${vendor}`) }), alert: true };
  const values = { name: component };
  const inTheWay = (): Note =>
    components.length === 1
      ? { text: t("remove.component.last", values), alert: true }
      : reached.length === 1 && reached[0] === said
        ? { text: t("remove.component.alone", values), alert: true }
        : null;
  const whyNot: Note = left.state === "failed" && left.said ? { text: t("remove.component.unread", { ...values, why: left.said }), alert: true } : null;
  const note: Note = returned
    ? null
    : (unread(projects.state, "github") ??
      (!found ? { text: t("remove.tenant.file"), alert: true } : null) ??
      (step === 1 ? inTheWay() : (whyNot ?? unread(left.state, "gcp") ?? (left.state === "read" && left.answer.has.length === 0 ? { text: t("remove.component.none", values) } : null))));

  const input = { owner: found?.repository.owner, name: found?.repository.name, project, component };
  const body =
    returned ??
    (note
      ? ""
      : step === 1
        ? JSON.stringify({ kind: OUT_KIND, input })
        : JSON.stringify({ kind: REMOVE_KIND, input: { ...input, has: left.state === "read" ? left.answer.has : [] } }));
  const planned = usePlan(body);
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
            <b>{t("remove.step", { step })}</b> {t(step === 1 ? "remove.component.file.about" : "remove.component.cloud.about", values)}
          </>
        )
      }
      note={note}
      planned={planned}
      connections={connections}
      not={step === 1 ? t("remove.component.file.not") : null}
      failed={now.failed}
      vendor={step === 1 ? "github" : "gcp"}
      ready={step === 1 || typed.trim() === component}
      busy={now.busy}
      danger={step === 1 ? undefined : title}
      onStart={() => now.start(body)}
      back={projectPath(project)}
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
