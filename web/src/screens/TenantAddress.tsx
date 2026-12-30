import { useI18n, type TextKey } from "../i18n/I18nProvider";
import type { Connection } from "./Connections";
import { PROJECTS_API, environmentPath, list, projectName, record, word, type ProjectsAnswer } from "./Overview";
import { Screen } from "./PlatformTasks";
import { useRead, type Stopped } from "./readings";
import { usePlan, useStart } from "./starting";

// The screen of a tenant. "tenant" is in the path so that no name of one is
// taken for another screen of the environment.
export const tenantPath = (project: string, environment: string, tenant: string) => `${environmentPath(project, environment)}/tenant/${encodeURIComponent(tenant)}`;

// "Make the address" of a tenant (docs/layout.md, "Tenants"): the page that
// shows what it creates, before the task starts. The tenant is in the
// project file and its address is not in the cloud yet. It costs nothing.
const KIND = "make tenant address";
export const TENANT_ADDRESS_KEY = "aleogr.tenantAddress";

export const tenantAddressPath = (project: string, environment: string, tenant: string) =>
  `${tenantPath(project, environment, tenant)}/address`;

// Under the address of a tenant that is not made yet: what makes it. On a
// phone it also says so, right there; on a wide window the status does.
export function MakeAddress({ project, environment, tenant }: { project: string; environment: string; tenant: string }) {
  const { t } = useI18n();
  return (
    <>
      <span className="environment-small tenant-narrow">{t("environment.tenant.noAddress")}</span>
      <a className="tenant-make" href={tenantAddressPath(project, environment, tenant)}>
        {t("tenant.address.make")}
      </a>
    </>
  );
}

// What the page was asked for: /console/projects/loja/uat/tenant/acme/address.
export function tenantAddressAsked(path: string): { project: string; environment: string; tenant: string } | null {
  const found = /^\/console\/projects\/([^/]+)\/([^/]+)\/tenant\/([^/]+)\/address$/.exec(path);
  if (!found) return null;
  try {
    return { project: decodeURIComponent(found[1]), environment: decodeURIComponent(found[2]), tenant: decodeURIComponent(found[3]) };
  } catch {
    return null;
  }
}

export function TenantAddress({
  project,
  environment,
  tenant,
  connections,
  search = "",
  turn = 0,
  leave = (to: string) => window.location.assign(to),
}: {
  project: string;
  environment: string;
  tenant: string;
  connections: Connection[] | null;
  search?: string;
  turn?: number;
  leave?: (to: string) => void;
}) {
  const { t } = useI18n();
  const projects = useRead<ProjectsAnswer>(PROJECTS_API, turn);
  const { start, busy, failed, before } = useStart({
    storage: TENANT_ADDRESS_KEY,
    back: tenantAddressPath(project, environment, tenant),
    vendor: "gcp",
    search,
    leave,
  });
  const found = projects.state === "read" ? (projects.answer.projects ?? []).find((p) => p.file.valid && projectName(p) === project) : undefined;
  const content = record(found?.file.content);
  const said = list(content.environments)
    .map(record)
    .find((e) => word(e.name) === environment);
  const there = list(said?.tenants).some((x) => word(record(x).name) === tenant);
  const body =
    before ??
    (found && there ? JSON.stringify({ kind: KIND, input: { owner: found.repository.owner, name: found.repository.name, project, environment, tenant } }) : "");
  const planned = usePlan(body);

  let note: { text: string; alert?: boolean } | null = null;
  if (before) note = null;
  else if (projects.state === "reading") note = { text: t("overview.reading") };
  else if (projects.state !== "read")
    note = { text: t(`overview.unread.${projects.state as "failed" | Stopped}` as TextKey, { vendor: t("connections.vendor.github") }), alert: true };
  else if (!there) note = { text: t("tenant.address.none"), alert: true };

  return (
    <Screen
      title={t("tenant.address.title", { name: tenant })}
      under={[word(content.displayName) || project, environment].join(" · ")}
      about={t("tenant.address.about", { environment })}
      note={note}
      planned={planned}
      connections={connections}
      not={t("initialize.not")}
      failed={failed}
      ready
      busy={busy}
      onStart={() => start(body)}
      back={environmentPath(project, environment)}
      backText="initialize.back"
    />
  );
}
