import { useI18n, type TextKey } from "../i18n/I18nProvider";
import type { Connection } from "./Connections";
import { PROJECTS_API, list, projectName, record, word, type ProjectsAnswer } from "./Overview";
import { Screen } from "./PlatformTasks";
import { useRead, type Stopped } from "./readings";
import { usePlan, useStart } from "./starting";

// The fourth part of a launch (docs/layout.md, "Launching"): prd answers at
// the project's own domain, closed, with a guest list nobody is on yet. The
// page shows what it creates before the task starts. It costs nothing.
const KIND = "make own address";
const PRD = "prd";
export const OWN_ADDRESS_KEY = "aleogr.ownAddress";

const launchPath = (project: string) => `/console/launch/${encodeURIComponent(project)}`;
export const ownAddressPath = (project: string) => `${launchPath(project)}/address`;

// What the page was asked for: /console/launch/loja/address.
export function ownAddressAsked(path: string): string | null {
  const found = /^\/console\/launch\/([^/]+)\/address$/.exec(path);
  if (!found) return null;
  try {
    return decodeURIComponent(found[1]);
  } catch {
    return null;
  }
}

export function OwnAddress({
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
  const { start, busy, failed, before } = useStart({ storage: OWN_ADDRESS_KEY, back: ownAddressPath(project), vendor: "gcp", search, leave });
  const found = projects.state === "read" ? (projects.answer.projects ?? []).find((p) => p.file.valid && projectName(p) === project) : undefined;
  const content = record(found?.file.content);
  const address = record(
    list(content.environments)
      .map(record)
      .find((e) => word(e.name) === PRD)?.address,
  );
  const domain = word(address.kind) === "own" ? word(address.domain) : "";
  // How each service or static site is reached there, as the file says.
  const door = Object.fromEntries(
    list(content.components)
      .map(record)
      .filter((c) => (word(c.kind) === "service" || word(c.kind) === "static") && (word(c.address) === "main" || word(c.address) === "path"))
      .map((c) => [word(c.name), word(c.address)]),
  );
  const ready = !!found && domain !== "" && Object.keys(door).length > 0;
  const body =
    before ?? (ready ? JSON.stringify({ kind: KIND, input: { owner: found.repository.owner, name: found.repository.name, project, environment: PRD, domain, door } }) : "");
  const planned = usePlan(body);

  let note: { text: string; alert?: boolean } | null = null;
  if (before) note = null;
  else if (projects.state === "reading") note = { text: t("overview.reading") };
  else if (projects.state !== "read")
    note = { text: t(`overview.unread.${projects.state as "failed" | Stopped}` as TextKey, { vendor: t("connections.vendor.github") }), alert: true };
  else if (!ready) note = { text: t("launch.address.none"), alert: true };

  return (
    <Screen
      title={domain ? t("launch.address.title", { domain }) : t("launch.address")}
      under={[word(content.displayName) || project, PRD].join(" · ")}
      about={t("launch.address.about")}
      note={note}
      planned={planned}
      connections={connections}
      not={domain ? t("launch.address.not", { domain }) : t("initialize.not")}
      failed={failed}
      ready
      busy={busy}
      onStart={() => start(body)}
      back={launchPath(project)}
      backText="launch.back"
    />
  );
}
