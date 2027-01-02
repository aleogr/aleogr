import { useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import type { Connection } from "./Connections";
import { ComponentFields, GO, type Component } from "./NewProject";
import { PROJECTS_API, list, projectName, projectPath, record, word, type ProjectsAnswer } from "./Overview";
import { Screen } from "./PlatformTasks";
import { useRead, type Stopped } from "./readings";
import { usePlan, useSettled, useStart } from "./starting";

// One more component in a project that exists (docs/layout.md, "Changing"):
// the form of the wizard and, under it, what the task will do. It is written
// in the project file, with its tests and its first files, by a pull request.
const KIND = "add component";
export const ADD_COMPONENT_KEY = "aleogr.addComponent";

// Not under /console/projects/<project>/: there, the next name is an environment.
export const addComponentPath = (project: string) => `/console/add-component/${encodeURIComponent(project)}`;

// What the page was asked for: /console/add-component/loja.
export function addComponentAsked(path: string): { project: string } | null {
  const found = /^\/console\/add-component\/([^/]+)$/.exec(path);
  if (!found) return null;
  try {
    return { project: decodeURIComponent(found[1]) };
  } catch {
    return null;
  }
}

// The dashed block under the components. A project on its way out takes
// none (docs/layout.md, "Removing").
export function AddComponentBlock({ project, environments }: { project: string; environments: number }) {
  const { t } = useI18n();
  if (environments === 0) return null;
  return (
    <a className="new-dashed project-add" href={addComponentPath(project)}>
      {"+ "}
      {t("new.component.add")}
    </a>
  );
}

// Why a component cannot have this name, or nothing (docs/naming.md).
export function wrongComponent(
  name: string,
  rest: { components: string[]; environments: string[]; tenants: string[] },
): { key: TextKey; values?: Record<string, string | number> } | null {
  if (name.length > 14) return { key: "new.name.long", values: { count: name.length } };
  if (!/^[a-z][a-z0-9]{2,13}$/.test(name)) return { key: "new.name.bad" };
  if (["dev", "prd"].includes(name)) return { key: "new.name.never" };
  if (rest.components.includes(name)) return { key: "component.there" };
  if (rest.environments.includes(name)) return { key: "component.isEnvironment" };
  if (rest.tenants.includes(name)) return { key: "component.isTenant" };
  return null;
}

// The properties of a component as a task takes them: what its kind does
// not have is left empty.
export type Properties = { version: string; address: string; public: boolean; database: boolean; schedule: string };
export const propertiesOf = (c: Component, database: boolean): Properties => ({
  version: c.kind === "static" ? "" : c.version.trim(),
  address: c.kind === "job" ? "" : c.address,
  public: c.kind !== "job" && c.public,
  database: c.kind !== "static" && database && c.database,
  schedule: c.kind === "job" ? c.schedule.trim() : "",
});

const inside = (a: string, b: string) => a === b || b === "." || a.startsWith(`${b}/`);

export function AddComponent({
  project,
  connections,
  search = "",
  turn = 0,
  wait = 400,
  leave = (to: string) => window.location.assign(to),
}: {
  project: string;
  connections: Connection[] | null;
  search?: string;
  turn?: number;
  wait?: number;
  leave?: (to: string) => void;
}) {
  const { t } = useI18n();
  const projects = useRead<ProjectsAnswer>(PROJECTS_API, turn);
  const { start, busy, failed, before } = useStart({ storage: ADD_COMPONENT_KEY, back: addComponentPath(project), vendor: "github", search, leave });
  // Back from the vendor, the form shows what was asked before leaving.
  const [typed, setTyped] = useState<Partial<Component>>(() => asked(before, project));

  const found = projects.state === "read" ? (projects.answer.projects ?? []).find((p) => p.file.valid && projectName(p) === project) : undefined;
  const content = record(found?.file.content);
  const components = list(content.components).map(record);
  const environments = list(content.environments).map(record);
  const database = !!content.database;
  const go = word(components.find((c) => word(c.version))?.version) || GO;
  const form: Component = { name: "", kind: "service", path: "", version: go, address: "path", public: false, database, schedule: "", ...typed };

  const wrong = wrongComponent(form.name, {
    components: components.map((c) => word(c.name)),
    environments: environments.map((e) => word(e.name)),
    tenants: environments.flatMap((e) => list(e.tenants).map((n) => word(record(n).name))),
  });
  const mainOf = word(components.find((c) => c.address === "main")?.name);
  const folder = form.path.trim();
  const folderOf = folder && word(components.find((c) => inside(folder, word(c.path)) || inside(word(c.path), folder))?.name);

  let note: { text: string; alert?: boolean } | null = null;
  if (projects.state === "reading") note = { text: t("overview.reading") };
  else if (projects.state !== "read")
    note = { text: t(`overview.unread.${projects.state as "failed" | Stopped}` as TextKey, { vendor: t("connections.vendor.github") }), alert: true };
  else if (!found) note = { text: t("remove.tenant.file"), alert: true };
  else if (environments.length === 0) note = { text: t("environment.add.leaving") };
  else if (form.name === "") note = { text: t("component.add.missing") };
  else if (folderOf) note = { text: t("component.folder.taken", { name: folderOf }), alert: true };
  else if (wrong || !folder || (form.kind !== "static" && !form.version.trim()) || (form.kind !== "job" && form.address === "main" && mainOf)) note = { text: t("change.missing") };

  const component = { name: form.name, kind: form.kind, path: folder, ...propertiesOf(form, database) };
  const body = note ? "" : JSON.stringify({ kind: KIND, input: { owner: found?.repository.owner, name: found?.repository.name, project, component } });
  const settled = useSettled(body, wait);
  const planned = usePlan(settled);

  return (
    <Screen
      title={t("component.add.title")}
      under={[word(content.displayName) || project, found && `${found.repository.owner}/${found.repository.name}`].filter(Boolean).join(" · ")}
      about={t("component.add.about")}
      note={note}
      top={
        environments.length > 0 && (
          <div className="new-card">
            <div className="new-card-body new-card-only">
              <ComponentFields value={form} database={database} wrong={wrong} mainOf={mainOf} onChange={(change) => setTyped({ ...typed, ...change })} />
            </div>
          </div>
        )
      }
      planned={planned}
      connections={connections}
      not={t("component.add.not", { folder })}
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

// What a kept task asked of this project, as the form holds it.
function asked(body: string | null, project: string): Partial<Component> {
  try {
    const input = record(record(JSON.parse(body ?? "null")).input);
    return input.project === project ? (record(input.component) as Partial<Component>) : {};
  } catch {
    return {};
  }
}
