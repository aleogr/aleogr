import { useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import type { Connection } from "./Connections";
import { Field, Switch } from "./NewProject";
import { CLOUD_API, PROJECTS_API, environmentPath, list, projectName, record, word, type CloudAnswer, type ProjectsAnswer } from "./Overview";
import { PLATFORM, Screen, drawn } from "./PlatformTasks";
import { useRead, type Stopped } from "./readings";
import { usePlan, useStart } from "./starting";

// "Initialize" (docs/layout.md, "Environment"): the page that shows what
// giving an environment its box in the cloud creates, before the task
// starts. It costs nothing, so "Start" waits for no switch; only a schedule
// past the free ones of the vendor is charged, and then a switch says the
// cost was seen. Opened for an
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

// schedules: how many there are outside this environment, when counted.
export type InitializeReady = { folder?: "yes" | "no" | "unknown"; schedules?: number };

// The shape of an e-mail address, as the service checks it.
export const MAIL = /^[^\s@<>"',;]+@[a-z0-9.-]+\.[a-z]{2,}$/;

function withoutGuest(body: string): string {
  try {
    const all = JSON.parse(body) as Record<string, unknown>;
    delete all.guest;
    return JSON.stringify(all);
  } catch {
    return body;
  }
}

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
  const ready = useRead<InitializeReady>(`${INITIALIZE_READY_API}?project=${encodeURIComponent(project)}&environment=${encodeURIComponent(environment)}`, turn);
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
  // An environment that receives by promotion says where from: nothing is
  // made there for the automation of the project.
  const versions = record(said?.versions);
  const from = word(versions.source) === "promoted" ? word(versions.from) || undefined : undefined;
  const ofKind = (kind: string) =>
    list(content.components)
      .map(record)
      .filter((c) => word(c.kind) === kind)
      .map((c) => word(c.name))
      .sort();
  const services = ofKind("service");
  // A static site is a small service; a job runs, ends and stops. Absent
  // from what is sent when the project has none.
  const some = (names: string[]) => (names.length > 0 ? names : undefined);
  const sites = some(ofKind("static"));
  const jobs = some(ofKind("job"));
  // When each job that starts by itself does. What a schedule costs
  // depends on how many are there already: the count goes with it, when
  // it was read.
  const timed = Object.fromEntries(
    list(content.components)
      .map(record)
      .filter((c) => word(c.kind) === "job" && word(c.schedule) !== "")
      .map((c) => [word(c.name), word(c.schedule)]),
  );
  const schedules = Object.keys(timed).length > 0 ? timed : undefined;
  // Who uses the database of the environment, when it lives in the shared
  // instance: each is let in as itself, with no password. An instance of
  // the environment's own is not made here.
  const kept = word(record(said?.database).instance);
  const users = list(content.components)
    .map(record)
    .filter((c) => (word(c.kind) === "service" || word(c.kind) === "job") && word(c.database) === "project")
    .map((c) => word(c.name))
    .sort();
  const database = kept === "shared" && users.length > 0 ? users : undefined;
  // The environment of a launch (docs/layout.md, "Launching"): its services
  // have a ceiling, and its address is made in another part.
  const open = word(said?.access) === "open";
  const instances = open ? Number(said?.instances) || undefined : undefined;
  const domain = open ? word(record(said?.address).domain) : "";
  // Its programs would be born without their database.
  const noDatabase = open && kept === "own" && users.length > 0;
  const counted = ready.state === "read" && typeof ready.answer.schedules === "number" ? ready.answer.schedules : undefined;
  const elsewhere = schedules ? counted : undefined;
  const counting = schedules !== undefined && ready.state === "reading";
  // How each service or static site is reached at the address of the
  // environment, when it is closed and under the console's domain: then
  // it gets its door.
  const reached = Object.fromEntries(
    list(content.components)
      .map(record)
      .filter((c) => (word(c.kind) === "service" || word(c.kind) === "static") && (word(c.address) === "main" || word(c.address) === "path"))
      .map((c) => [word(c.name), word(c.address)]),
  );
  const door =
    word(said?.access) === "closed" && word(record(said?.address).kind) === "aleogr" && Object.keys(reached).length > 0 ? reached : undefined;
  // With the address of the environment go the ones of its tenants.
  const tenants = door
    ? some(
        list(said?.tenants)
          .map((x) => word(record(x).name))
          .sort(),
      )
    : undefined;
  const inCloud =
    cloud.state === "read" && project !== PLATFORM
      ? (cloud.answer.projects ?? []).find((p) => p.name === project)?.environments?.find((e) => e.name === environment)
      : undefined;

  // Already in the cloud: the same box, so that only what is missing is
  // created. A box with another shape of name is not one to complete.
  const boxEnd = inCloud ? (new RegExp(`^aleogr-${environment}-${project}-([a-z0-9]{4})$`).exec(inCloud.box.id)?.[1] ?? "") : end;
  // The first guest, when the environment gets its address. Who it is goes
  // beside what the task takes, never inside it; what is laid out knows
  // only whether there is one.
  const [guest, setGuest] = useState("");
  const named = door ? guest.trim() : "";
  const wrong = named !== "" && !MAIL.test(named);
  const has = named !== "" && !wrong ? true : undefined;
  const input = { owner: found?.repository.owner, name: found?.repository.name, project, environment, region, suffix: boxEnd, services, sites, jobs, schedules, elsewhere, database, door, guest: has, tenants, from, instances };
  const asked = found && said && cloud.state === "read" && boxEnd && !counting && !noDatabase ? { kind: "initialize environment", input } : null;
  // Back from the vendor, what was kept starts as it was; it is laid out
  // without the guest.
  const sent = before ?? (asked ? JSON.stringify(has ? { ...asked, guest: named } : asked) : "");
  const planned = usePlan(before ? withoutGuest(before) : asked ? JSON.stringify(asked) : "");

  const unread = (state: "failed" | Stopped, vendor: "github" | "gcp") => ({
    text: t(`overview.unread.${state}` as TextKey, { vendor: t(`connections.vendor.${vendor}`) }),
    alert: true,
  });
  let note: { text: string; alert?: boolean } | null = null;
  if (before) note = null;
  else if (projects.state === "reading" || cloud.state === "reading" || counting) note = { text: t("overview.reading") };
  else if (projects.state !== "read") note = unread(projects.state as "failed" | Stopped, "github");
  else if (cloud.state !== "read") note = unread(cloud.state as "failed" | Stopped, "gcp");
  else if (!found || !said) note = { text: t("initialize.none"), alert: true };
  else if (inCloud && !boxEnd) note = { text: t("initialize.exists", { box: inCloud.box.id }) };
  else if (noDatabase) note = { text: t("launch.noDatabase"), alert: true };
  const noRole = ready.state === "read" && ready.answer.folder === "no";
  // Something in the plan is charged: Start waits for the cost to be seen.
  const costs = planned.state === "read" && planned.plan.before.some((line) => (line.cost ?? "") !== "");
  const [seen, setSeen] = useState(false);

  const displayName = word(content.displayName) || project;
  return (
    <Screen
      title={t("initialize.title", { environment })}
      under={[displayName, t("connections.vendor.gcp"), region].filter(Boolean).join(" · ")}
      about={inCloud && boxEnd ? t("initialize.again", { box: inCloud.box.id }) : t(from ? "initialize.about.promoted" : "initialize.about", { from: from ?? "" })}
      note={note}
      planned={planned}
      connections={connections}
      not={domain ? t("initialize.not.launch", { domain }) : t(kept === "own" ? "initialize.not.own" : "initialize.not")}
      top={
        <>
          {door && !before && (
            <Field
              label={t("initialize.guest")}
              note={
                <>
                  {wrong && (
                    <span className="new-note new-wrong" role="alert">
                      {t("initialize.guest.wrong")}
                    </span>
                  )}
                  <span className="new-note">{t("initialize.guest.about")}</span>
                </>
              }
            >
              <input type="text" inputMode="email" autoComplete="off" spellCheck={false} placeholder={t("initialize.guest.example")} value={guest} onChange={(e) => setGuest(e.target.value)} />
            </Field>
          )}
          {noRole && (
            <p className="new-refused" role="alert">
              <strong>{t("platform.create.role")}</strong> {t("initialize.role.about")}{" "}
              <a href={ROLE_HELP} target="_blank" rel="noreferrer">
                {t("platform.create.role.how")}
              </a>
            </p>
          )}
        </>
      }
      failed={failed}
      ready={!noRole && !wrong && (!costs || seen)}
      busy={busy}
      onStart={() => start(sent)}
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
