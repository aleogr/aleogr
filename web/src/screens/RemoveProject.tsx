import { useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import type { Connection } from "./Connections";
import { CLOUD_API, PROJECTS_API, joined, list, projectPath, record, systemOf, word, type CloudAnswer, type ProjectsAnswer, type Row } from "./Overview";
import { Screen } from "./PlatformTasks";
import { travelled } from "./Project";
import { useRead, type Stopped } from "./readings";
import { removeEnvironmentPath } from "./RemoveEnvironment";
import { usePlan, useStart } from "./starting";

// "Remove" of a project (docs/layout.md, "Removing"): one environment at a
// time, each on its own page, and the project file last, by a pull request.
// The repository stays (decision 76).
const OUT_KIND = "take project out";
export const PROJECT_OUT_KEY = "aleogr.projectOut";

export const removeProjectPath = (project: string) => `${projectPath(project)}/remove`;

// What the page was asked for: /console/projects/loja/remove.
export function removeProjectAsked(path: string): string | null {
  const found = /^\/console\/projects\/([^/]+)\/remove$/.exec(path);
  if (!found) return null;
  try {
    return decodeURIComponent(found[1]);
  } catch {
    return null;
  }
}

export function RemoveProject({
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
  const cloud = useRead<CloudAnswer>(CLOUD_API, turn);
  const back = removeProjectPath(project);
  const file = useStart({ storage: PROJECT_OUT_KEY, back, vendor: "github", search, leave });
  // The last part shows its plan on this same page once it is asked for.
  const [asked, setAsked] = useState(file.before !== null);

  const block =
    projects.state === "read" && cloud.state === "read" ? joined(projects.answer, cloud.answer).find((b) => b.name === project && b.repository && b.file?.valid) : undefined;
  const title = t("remove.title", { name: project });
  const under = [block?.displayName ?? project, block?.repository && `${block.repository.owner}/${block.repository.name}`].filter(Boolean).join(" · ");

  type Note = { text: string; alert?: boolean } | null;
  const unread = (state: string, vendor: "github" | "gcp"): Note =>
    state === "reading"
      ? { text: t("overview.reading") }
      : state === "read"
        ? null
        : { text: t(`overview.unread.${state as "failed" | Stopped}` as TextKey, { vendor: t(`connections.vendor.${vendor}`) }), alert: true };
  const note: Note = file.before
    ? null
    : (unread(projects.state, "github") ?? unread(cloud.state, "gcp") ?? (!block ? { text: t("remove.tenant.file"), alert: true } : null));

  const rows = block?.rows ?? [];
  const usesDatabase = list(record(block?.file?.content).components).some((c) => word(record(c).database) === "project");
  const showing = asked && (file.before !== null || (!note && rows.length === 0));
  const body = file.before ?? (showing ? JSON.stringify({ kind: OUT_KIND, input: { owner: block?.repository?.owner, name: block?.repository?.name, project } }) : "");
  const planned = usePlan(body);

  if (note || showing) {
    return (
      <Screen
        title={title}
        under={under}
        about={note ? null : t("remove.project.file.about")}
        note={note}
        planned={planned}
        connections={connections}
        not={t("remove.project.file.not")}
        failed={file.failed}
        vendor="github"
        ready
        busy={file.busy}
        onStart={() => file.start(body)}
        back={note ? projectPath(project) : back}
        backText="remove.back"
      />
    );
  }

  // Halfway out first, and the ones that receive versions before the one
  // they receive them from.
  const order = [...rows.filter((r) => !r.inFile), ...travelled(rows.filter((r) => r.inFile)).reverse()];
  const receives = (r: Row, from: Row) =>
    r.name !== from.name &&
    (word(record(r.said?.versions).from) === from.name ||
      // What was promoted runs from where it was first published.
      (!!r.box && !!from.box && systemOf(r.box).some((x) => word(x.fields?.version).includes(`/${from.box?.box.id}/`))));
  const parts = order.map((r) => {
    const before = order.find((o) => receives(o, r));
    const remove = t("remove.title", { name: r.name });
    return {
      name: t("remove.way.environment", { name: r.name }),
      now: before
        ? t("remove.project.waits", { name: before.name, from: r.name })
        : t(!r.inFile ? "remove.project.halfway" : r.inCloud ? "remove.project.both" : "remove.project.onlyFile"),
      action: before ? (
        <button type="button" className="automation-button automation-tonal" disabled>
          {remove}
        </button>
      ) : (
        <a className="automation-button" href={removeEnvironmentPath(project, r.name)}>
          {r.inFile ? remove : t("remove.finish")}
        </a>
      ),
    };
  });
  parts.push({
    name: t("remove.project.file"),
    now: t(rows.length > 0 ? "remove.project.waitsAll" : "remove.project.ready"),
    action: (
      <button type="button" className={`automation-button${rows.length > 0 ? " automation-tonal" : ""}`} disabled={rows.length > 0} onClick={() => setAsked(true)}>
        {t("remove.project.out")}
      </button>
    ),
  });

  return (
    <main className="resource new">
      <div className="new-title">
        <h1>{title}</h1>
      </div>
      <p className="resource-note">{under}</p>
      <section className="new-body" aria-label={title}>
        <p className="new-about">{t("remove.project.about")}</p>
        <section aria-labelledby="remove-left">
          <h3 id="remove-left">{t("remove.project.left")}</h3>
          <table className="new-table new-leaves new-parts">
            <thead>
              <tr>
                <th scope="col">{t("remove.column.part")}</th>
                <th scope="col">{t("new.column.now")}</th>
                <th scope="col">{t("remove.column.do")}</th>
              </tr>
            </thead>
            <tbody>
              {parts.map((p, n) => (
                <tr key={p.name}>
                  <td>{`${n + 1}. ${p.name}`}</td>
                  <td className="new-where">{p.now}</td>
                  <td className="new-where">{p.action}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
        <section aria-labelledby="remove-stays">
          <h3 id="remove-stays">{t("remove.stays")}</h3>
          <table className="new-table new-leaves">
            <thead>
              <tr>
                <th scope="col">{t("new.column.what")}</th>
                <th scope="col">{t("new.column.where")}</th>
                <th scope="col">{t("remove.column.until")}</th>
              </tr>
            </thead>
            <tbody>
              <tr>
                <td>
                  {t("remove.project.repository", { name: `${block?.repository?.owner}/${block?.repository?.name}` })}{" "}
                  <a href={`${block?.repository?.link}/settings`} target="_blank" rel="noreferrer">
                    {t("remove.project.archive")}
                  </a>
                  {t("remove.project.ifYouWant")}
                </td>
                <td className="new-where" data-title={t("new.column.where")}>
                  {t("connections.vendor.github")}
                </td>
                <td className="new-where" data-title={t("remove.column.until")}>
                  {t("remove.project.always")}
                </td>
              </tr>
              {usesDatabase && (
                <tr>
                  <td>{t("remove.project.copies")}</td>
                  <td className="new-where" data-title={t("new.column.where")}>
                    {t("connections.vendor.gcp")}
                  </td>
                  <td className="new-where" data-title={t("remove.column.until")}>
                    {t("remove.project.copiesUntil")}
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </section>
        <p className="new-not">{t("remove.project.stop")}</p>
        <div className="automation-actions">
          <a className="automation-button automation-tonal" href={projectPath(project)}>
            {t("remove.back")}
          </a>
        </div>
      </section>
    </main>
  );
}
