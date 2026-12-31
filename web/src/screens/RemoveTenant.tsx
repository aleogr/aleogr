import { useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import type { Connection } from "./Connections";
import { guestsApi, type GuestsAnswer } from "./Guests";
import { Field } from "./NewProject";
import { CLOUD_API, DOORS_API, PROJECTS_API, environmentPath, list, projectName, record, word, type CloudAnswer, type DoorsAnswer, type ProjectsAnswer } from "./Overview";
import { Screen } from "./PlatformTasks";
import { useRead, type Stopped } from "./readings";
import { atDoor } from "./said";
import { usePlan, useStart } from "./starting";
import { tenantPath } from "./TenantAddress";

// "Remove" of a tenant (docs/layout.md, "Removing"): it leaves the project
// file by a pull request and, once that is merged, the cloud. The page is
// one and the same; which step it shows is what the file says now.
const OUT_KIND = "take tenant out";
const REMOVE_KIND = "remove tenant";
export const TENANT_OUT_KEY = "aleogr.tenantOut";
export const REMOVE_TENANT_KEY = "aleogr.removeTenant";

export const removeTenantPath = (project: string, environment: string, tenant: string) => `${tenantPath(project, environment, tenant)}/remove`;

// What the page was asked for: /console/projects/loja/uat/tenant/acme/remove.
export function removeTenantAsked(path: string): { project: string; environment: string; tenant: string } | null {
  const found = /^\/console\/projects\/([^/]+)\/([^/]+)\/tenant\/([^/]+)\/remove$/.exec(path);
  if (!found) return null;
  try {
    return { project: decodeURIComponent(found[1]), environment: decodeURIComponent(found[2]), tenant: decodeURIComponent(found[3]) };
  } catch {
    return null;
  }
}

export function RemoveTenant({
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
  const cloud = useRead<CloudAnswer>(CLOUD_API, turn);
  const doors = useRead<DoorsAnswer>(DOORS_API, turn);
  const back = removeTenantPath(project, environment, tenant);
  const file = useStart({ storage: TENANT_OUT_KEY, back, vendor: "github", search, leave });
  const gone = useStart({ storage: REMOVE_TENANT_KEY, back, vendor: "gcp", search, leave });
  const [typed, setTyped] = useState("");

  const found = projects.state === "read" ? (projects.answer.projects ?? []).find((p) => p.file.valid && projectName(p) === project) : undefined;
  const content = record(found?.file.content);
  const said = list(content.environments)
    .map(record)
    .find((e) => word(e.name) === environment);
  const inFile = list(said?.tenants).some((x) => word(record(x).name) === tenant);
  const dedicated =
    cloud.state === "read"
      ? ((cloud.answer.projects ?? []).find((p) => p.name === project)?.environments?.find((e) => e.name === environment)?.tenants?.find((x) => x.name === tenant)?.resources ?? [])
      : [];
  const left = doors.state === "read" ? atDoor(doors.answer, project, environment).find((x) => x.name === tenant) : undefined;

  const guests = useRead<GuestsAnswer>(!inFile && left?.listed ? guestsApi(project, environment, tenant) : "", turn);

  const step = file.before ? 1 : gone.before ? 2 : inFile ? 1 : 2;
  // On the way back from the vendor, what was shown is what starts.
  const returned = file.before ?? gone.before;

  type Note = { text: string; alert?: boolean } | null;
  const unread = (state: string, vendor: "github" | "gcp" | "cloudflare"): Note =>
    state === "reading"
      ? { text: t("overview.reading") }
      : state === "read"
        ? null
        : { text: t(`overview.unread.${state as "failed" | Stopped}` as TextKey, { vendor: t(`connections.vendor.${vendor}`) }), alert: true };
  const note: Note = returned
    ? null
    : (unread(projects.state, "github") ??
      (!found ? { text: t("remove.tenant.file"), alert: true } : null) ??
      unread(cloud.state, "gcp") ??
      (dedicated.length > 0 ? { text: t("remove.tenant.dedicated", { name: tenant }), alert: true } : null) ??
      (step === 1 ? null : (unread(doors.state, "cloudflare") ?? (!left ? { text: t("remove.tenant.none", { name: tenant }) } : left.listed ? unread(guests.state, "cloudflare") : null))));

  const input = { owner: found?.repository.owner, name: found?.repository.name, project, environment, tenant };
  const body =
    returned ??
    (note
      ? ""
      : step === 1
        ? JSON.stringify({ kind: OUT_KIND, input })
        : JSON.stringify({
            kind: REMOVE_KIND,
            input: {
              ...input,
              stands: !!left?.stands,
              guests: guests.state === "read" ? guests.answer.guests.length : 0,
              database: !!word(record(said?.database).instance),
            },
          }));
  const planned = usePlan(body);
  const now = step === 1 ? file : gone;

  return (
    <Screen
      title={t("remove.title", { name: tenant })}
      under={[word(content.displayName) || project, environment].join(" · ")}
      about={
        // Until the readings end, which step it is is not known.
        note ? null : (
          <>
            <b>{t("remove.step", { step })}</b> {t(step === 1 ? "remove.tenant.file.about" : "remove.tenant.cloud.about", { name: tenant })}
          </>
        )
      }
      note={note}
      planned={planned}
      connections={connections}
      not={step === 1 ? t("remove.tenant.file.not", { name: tenant }) : null}
      failed={now.failed}
      vendor={step === 1 ? "github" : "gcp"}
      ready={step === 1 || typed.trim() === tenant}
      busy={now.busy}
      danger={step === 1 ? undefined : t("remove.title", { name: tenant })}
      onStart={() => now.start(body)}
      back={left || inFile || !found ? tenantPath(project, environment, tenant) : environmentPath(project, environment)}
      backText="remove.back"
    >
      {step === 2 && (
        <Field label={t("remove.type", { name: tenant })}>
          <input type="text" autoComplete="off" autoCapitalize="none" spellCheck={false} value={typed} onChange={(e) => setTyped(e.target.value)} />
        </Field>
      )}
    </Screen>
  );
}
