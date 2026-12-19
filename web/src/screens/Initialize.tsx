import { useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import type { Connection } from "./Connections";
import { CLOUD_API, PROJECTS_API, environmentPath, list, projectName, record, word, type CloudAnswer, type ProjectsAnswer } from "./Overview";
import { PLATFORM, Screen, drawn } from "./PlatformTasks";
import { useRead, type Stopped } from "./readings";
import { usePlan, useStart } from "./starting";

// "Initialize" (docs/layout.md, "Environment"): the page that shows what
// giving an environment its box in the cloud creates, before the task
// starts. It costs nothing, so "Start" waits for no switch. Opened for an
// environment that is already in the cloud, it completes it: the task
// creates only what is missing.
export const INITIALIZE_READY_API = "/api/initialize/ready";
const INITIALIZE_KEY = "aleogr.initialize";
// The vendor's page that tells how the role is given.
const ROLE_HELP = "https://cloud.google.com/resource-manager/docs/creating-managing-folders";

export const initializePath = (project: string, environment: string) => `${environmentPath(project, environment)}/initialize`;

// What the page was asked for: /console/projects/loja/uat/initialize.
export function initializeAsked(path: string): { project: string; environment: string } | null {
  const found = /^\/console\/projects\/([^/]+)\/([^/]+)\/initialize$/.exec(path);
  if (!found) return null;
  try {
    return { project: decodeURIComponent(found[1]), environment: decodeURIComponent(found[2]) };
  } catch {
    return null;
  }
}

export type InitializeReady = { folder?: "yes" | "no" | "unknown" };

export function Initialize({
  project,
  environment,
  connections,
  search = "",
  turn = 0,
  suffix,
  leave = (to: string) => window.location.assign(to),
}: {
  project: string;
  environment: string;
  connections: Connection[] | null;
  search?: string;
  turn?: number;
  suffix?: string;
  leave?: (to: string) => void;
}) {
  const { t } = useI18n();
  const here = initializePath(project, environment);
  const projects = useRead<ProjectsAnswer>(PROJECTS_API, turn);
  const cloud = useRead<CloudAnswer>(CLOUD_API, turn);
  const ready = useRead<InitializeReady>(`${INITIALIZE_READY_API}?project=${encodeURIComponent(project)}`, turn);
  const { start, busy, failed, before } = useStart({ storage: INITIALIZE_KEY, back: here, vendor: "gcp", search, leave });
  // Drawn once: the plan is the same each time it is asked again.
  const [end] = useState(() => suffix ?? drawn());

  // What the project file says of the environment.
  const found = projects.state === "read" ? (projects.answer.projects ?? []).find((p) => p.file.valid && projectName(p) === project) : undefined;
  const content = record(found?.file.content);
  const said = list(content.environments)
    .map(record)
    .find((e) => word(e.name) === environment);
  const region = word(said?.region);
  const services = list(content.components)
    .map(record)
    .filter((c) => word(c.kind) === "service")
    .map((c) => word(c.name))
    .sort();
  // How each service is reached at the address of the environment, when
  // it is closed and under the console's domain: then it gets its door.
  const reached = Object.fromEntries(
    list(content.components)
      .map(record)
      .filter((c) => word(c.kind) === "service" && (word(c.address) === "main" || word(c.address) === "path"))
      .map((c) => [word(c.name), word(c.address)]),
  );
  const door =
    word(said?.access) === "closed" && word(record(said?.address).kind) === "aleogr" && Object.keys(reached).length > 0 ? reached : undefined;
  const inCloud =
    cloud.state === "read" && project !== PLATFORM
      ? (cloud.answer.projects ?? []).find((p) => p.name === project)?.environments?.find((e) => e.name === environment)
      : undefined;

  // Already in the cloud: the same box, so that only what is missing is
  // created. A box with another shape of name is not one to complete.
  const boxEnd = inCloud ? (new RegExp(`^aleogr-${environment}-${project}-([a-z0-9]{4})$`).exec(inCloud.box.id)?.[1] ?? "") : end;
  const input = { owner: found?.repository.owner, name: found?.repository.name, project, environment, region, suffix: boxEnd, services, door };
  const sent = before ?? (found && said && cloud.state === "read" && boxEnd ? JSON.stringify({ kind: "initialize environment", input }) : "");
  const planned = usePlan(sent);

  const unread = (state: "failed" | Stopped, vendor: "github" | "gcp") => ({
    text: t(`overview.unread.${state}` as TextKey, { vendor: t(`connections.vendor.${vendor}`) }),
    alert: true,
  });
  let note: { text: string; alert?: boolean } | null = null;
  if (before) note = null;
  else if (projects.state === "reading" || cloud.state === "reading") note = { text: t("overview.reading") };
  else if (projects.state !== "read") note = unread(projects.state as "failed" | Stopped, "github");
  else if (cloud.state !== "read") note = unread(cloud.state as "failed" | Stopped, "gcp");
  else if (!found || !said) note = { text: t("initialize.none"), alert: true };
  else if (inCloud && !boxEnd) note = { text: t("initialize.exists", { box: inCloud.box.id }) };
  const noRole = ready.state === "read" && ready.answer.folder === "no";

  const displayName = word(content.displayName) || project;
  return (
    <Screen
      title={t("initialize.title", { environment })}
      under={[displayName, t("connections.vendor.gcp"), region].filter(Boolean).join(" · ")}
      about={inCloud && boxEnd ? t("initialize.again", { box: inCloud.box.id }) : t("initialize.about")}
      note={note}
      planned={planned}
      connections={connections}
      not={t("initialize.not")}
      top={
        noRole && (
          <p className="new-refused" role="alert">
            <strong>{t("platform.create.role")}</strong> {t("initialize.role.about")}{" "}
            <a href={ROLE_HELP} target="_blank" rel="noreferrer">
              {t("platform.create.role.how")}
            </a>
          </p>
        )
      }
      failed={failed}
      ready={!noRole}
      busy={busy}
      onStart={() => start(sent)}
      back={environmentPath(project, environment)}
      backText="initialize.back"
    />
  );
}
