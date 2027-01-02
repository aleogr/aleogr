import { useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { propertiesOf, type Properties } from "./AddComponent";
import { Changes } from "./Changes";
import type { Connection } from "./Connections";
import { ComponentProperties, Row, type Component } from "./NewProject";
import { PROJECTS_API, list, projectName, projectPath, record, word, type ProjectsAnswer } from "./Overview";
import { Screen } from "./PlatformTasks";
import { useRead, type Stopped } from "./readings";
import { usePlan, useSettled, useStart } from "./starting";

// "Change" of a component (docs/layout.md, "Changing"): what can change of
// it, filled in, and under it what changes and what the task will do. The
// change is only written in the project file, by a pull request.
const KIND = "change component";
export const CHANGE_COMPONENT_KEY = "aleogr.changeComponent";

export const changeComponentPath = (project: string, component: string) => `${projectPath(project)}/component/${encodeURIComponent(component)}/change`;

// What the page was asked for: /console/projects/loja/component/web/change.
export function changeComponentAsked(path: string): { project: string; component: string } | null {
  const found = /^\/console\/projects\/([^/]+)\/component\/([^/]+)\/change$/.exec(path);
  if (!found) return null;
  try {
    return { project: decodeURIComponent(found[1]), component: decodeURIComponent(found[2]) };
  } catch {
    return null;
  }
}

const atAddress = (address: string) => address === "main" || address === "path";

export function ChangeComponent({
  project,
  component,
  connections,
  search = "",
  turn = 0,
  wait = 400,
  leave = (to: string) => window.location.assign(to),
}: {
  project: string;
  component: string;
  connections: Connection[] | null;
  search?: string;
  turn?: number;
  wait?: number;
  leave?: (to: string) => void;
}) {
  const { t } = useI18n();
  const projects = useRead<ProjectsAnswer>(PROJECTS_API, turn);
  const back = changeComponentPath(project, component);
  const { start, busy, failed, before } = useStart({ storage: CHANGE_COMPONENT_KEY, back, vendor: "github", search, leave });
  // Back from the vendor, the form shows what was asked before leaving.
  const [touched, setTouched] = useState<Partial<Component>>(() => asked(before, project, component));

  const found = projects.state === "read" ? (projects.answer.projects ?? []).find((p) => p.file.valid && projectName(p) === project) : undefined;
  const content = record(found?.file.content);
  const components = list(content.components).map(record);
  const said = components.find((c) => word(c.name) === component);
  const others = components.filter((c) => c !== said);
  const database = !!content.database;
  const now: Component = {
    name: component,
    kind: (word(said?.kind) || "service") as Component["kind"],
    path: word(said?.path),
    version: word(said?.version),
    address: (word(said?.address) || "none") as Component["address"],
    public: said?.public === true,
    database: said?.database === "project",
    schedule: word(said?.schedule),
  };
  const form = { ...now, ...touched };
  const was = propertiesOf(now, true);
  const will = propertiesOf(form, database);
  const mainOf = word(others.find((c) => c.address === "main")?.name);

  const yes = (on: boolean) => t(on ? "change.yes" : "change.no");
  const address = (a: string) => t(`new.address.${a}` as TextKey);
  const schedule = (s: string) => s || t("new.schedule.none");
  const rows: [string, string, string][] = [];
  const row = <K extends keyof Properties>(key: K, name: TextKey, say: (value: Properties[K]) => string) => {
    if (was[key] !== will[key]) rows.push([t(name), say(was[key]), say(will[key])]);
  };
  if (said) {
    row("version", "new.language", (v) => v);
    row("address", "new.address", address);
    row("schedule", "new.schedule", schedule);
    row("public", "new.public", yes);
    row("database", "new.component.database", yes);
  }

  let note: { text: string; alert?: boolean } | null = null;
  if (projects.state === "reading") note = { text: t("overview.reading") };
  else if (projects.state !== "read")
    note = { text: t(`overview.unread.${projects.state as "failed" | Stopped}` as TextKey, { vendor: t("connections.vendor.github") }), alert: true };
  else if (!found) note = { text: t("remove.tenant.file"), alert: true };
  else if (!said) note = { text: t("change.notThere", { name: component }), alert: true };
  else if (rows.length === 0) note = { text: t("change.nothing") };
  else if (atAddress(was.address) && !atAddress(will.address) && !others.some((c) => atAddress(word(c.address)))) note = { text: t("component.nowhere", { name: component }), alert: true };
  else if ((now.kind !== "static" && !will.version) || (will.address === "main" && mainOf)) note = { text: t("change.missing") };

  const body = note
    ? ""
    : JSON.stringify({ kind: KIND, input: { owner: found?.repository.owner, name: found?.repository.name, project, component, kind: now.kind, was, will } });
  const settled = useSettled(body, wait);
  const planned = usePlan(settled);

  return (
    <Screen
      title={t("change.title", { name: component })}
      under={[word(content.displayName) || project, found && `${found.repository.owner}/${found.repository.name}`].filter(Boolean).join(" · ")}
      about={t("change.about")}
      note={note}
      top={
        said && (
          <>
            <div className="new-card">
              <div className="new-card-body new-card-only">
                <Row label={t("new.component.name")}>
                  <span className="new-fixed">{component}</span>
                </Row>
                <Row label={t("new.kind")}>
                  <span className="new-fixed">{t(`new.kind.${now.kind}` as TextKey)}</span>
                </Row>
                <Row label={t("new.folder")} tip={t("new.folder.tip")}>
                  <span className="new-fixed">{now.path}</span>
                </Row>
                <ComponentProperties value={form} database={database} mainOf={mainOf} onChange={(change) => setTouched({ ...touched, ...change })} />
              </div>
            </div>
            <p className="new-not">{t("component.fixed")}</p>
            {!note && <Changes rows={rows} />}
          </>
        )
      }
      planned={planned}
      connections={connections}
      not={t("change.not")}
      failed={failed}
      vendor="github"
      ready={settled === body}
      busy={busy}
      onStart={() => start(body)}
      back={projectPath(project)}
      backText="remove.back"
    />
  );
}

// What a kept task asked of this component, as the form holds it.
function asked(body: string | null, project: string, component: string): Partial<Component> {
  try {
    const input = record(record(JSON.parse(body ?? "null")).input);
    return input.project === project && input.component === component ? (record(input.will) as Partial<Component>) : {};
  } catch {
    return {};
  }
}
