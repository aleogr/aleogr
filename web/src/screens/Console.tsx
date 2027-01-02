import { useEffect, useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { CONNECTIONS_PATH, Connections, useConnections, type Session } from "./Connections";
import { COSTS_PATH, Costs } from "./Costs";
import { DOMAIN_PATH, Domain, DomainRecord, recordAsked } from "./Domain";
import { Environment, environmentAsked } from "./Environment";
import { Launch, launchAsked, launchPath } from "./Launch";
import { CloseAddress, OpenAddress, closeAsked, openAsked } from "./OpenAddress";
import { OwnAddress, ownAddressAsked } from "./OwnAddress";
import { AddEnvironment, addEnvironmentAsked } from "./AddEnvironment";
import { ProposeAutomation, automationAsked } from "./Automation";
import { Initialize, initializeAsked } from "./Initialize";
import { Tenant, tenantAsked } from "./Tenant";
import { RemoveComponent, removeComponentAsked } from "./RemoveComponent";
import { AddComponent, addComponentAsked } from "./AddComponent";
import { ChangeComponent, changeComponentAsked } from "./ChangeComponent";
import { ApplyChange, applyAsked } from "./ApplyChange";
import { ChangeEnvironment, changeEnvironmentAsked } from "./ChangeEnvironment";
import { RemoveEnvironment, removeEnvironmentAsked } from "./RemoveEnvironment";
import { RemoveProject, removeProjectAsked } from "./RemoveProject";
import { RemoveTenant, removeTenantAsked } from "./RemoveTenant";
import { TenantAddress, tenantAddressAsked, tenantPath } from "./TenantAddress";
import { NEW_PROJECT_PATH, NewProject } from "./NewProject";
import { NOT_MANAGED_PATH, NotManaged } from "./NotManaged";
import { Overview, environmentPath, projectPath } from "./Overview";
import { PLATFORM_PATH, Platform } from "./Platform";
import { CreateCopy, CreatePlatform, PLATFORM_COPY_PATH, PLATFORM_CREATE_PATH, PLATFORM_START_PATH, PLATFORM_TURN_ON_PATH, TurnOn } from "./PlatformTasks";
import { AutomaticStart } from "./PlatformStart";
import { Project, projectAsked } from "./Project";
import { Frame, PREFERENCES_PATH, type Step } from "./Frame";
import { Preferences } from "./Preferences";
import { Resource, resourceAsked, shortName } from "./Resource";
import { TASKS_API, TASKS_PATH, TaskScreen, Tasks, taskAsked, type TaskCounts, type TasksAnswer } from "./Tasks";
import { useRead } from "./readings";
import "./presentation.css";

export { PREFERENCES_PATH };
export const SESSION_PATH = "/api/session";
export const SIGN_OUT_PATH = "/api/auth/logout";
const OVERVIEW_PATH = "/console";

// Where the browser goes when the session is not there any more: the
// presentation, which says why and remembers the way back.
export function endedPath(path: string): string {
  return `/?signin=ended&next=${encodeURIComponent(path)}`;
}

// The console shows nothing before the service confirms the session.
export function Console({
  path,
  search = "",
  leave = (to) => window.location.replace(to),
}: {
  path: string;
  search?: string;
  leave?: (to: string) => void;
}) {
  const [session, setSession] = useState<Session | null>(null);

  useEffect(() => {
    let current = true;
    fetch(SESSION_PATH, { credentials: "same-origin" })
      .then((answer) => {
        if (!current) return;
        if (!answer.ok) return leave(endedPath(path));
        setSession({});
        // Since when and through whom, for the Connections screen.
        Promise.resolve()
          .then(() => answer.json())
          .then((body: Session) => current && setSession(body))
          .catch(() => {});
      })
      .catch(() => current && leave(endedPath(path)));
    return () => {
      current = false;
    };
    // The check runs once, when the console opens.
  }, []);

  if (!session) return null;
  return <Inside path={path} search={search} session={session} leave={leave} />;
}

// How long "Reading…" shows, at least, when the operator reads again.
const READING_SHOWN = 700;

// Inside the frame: each address opens its screen.
function Inside({
  path,
  search,
  session,
  leave,
}: {
  path: string;
  search: string;
  session: Session;
  leave: (to: string) => void;
}) {
  const { t } = useI18n();
  const reading = useConnections();
  // Reading again reads the connections and what the screen itself read.
  const [turn, setTurn] = useState(0);
  // An answer may come at once and change nothing on the screen: the sign
  // that it read stays long enough to be seen.
  const [held, setHeld] = useState(false);
  const readAgain = () => {
    setHeld(true);
    reading.again();
    setTurn((n) => n + 1);
  };
  useEffect(() => {
    if (turn === 0) return;
    const timer = setTimeout(() => setHeld(false), READING_SHOWN);
    return () => clearTimeout(timer);
  }, [turn]);
  // The sign of the tasks in the top bar: read with every screen, and
  // kept fresh by the Tasks screen while it is open.
  const listed = useRead<TasksAnswer>(TASKS_API + "?limit=50", turn);
  const [counts, setCounts] = useState<TaskCounts | null>(null);
  const [taskName, setTaskName] = useState("");
  // The task screens read by themselves while a task runs: the time in the
  // top bar follows them, and the sign is counted again when a task ends.
  const [tasksRead, setTasksRead] = useState<Date | null>(null);
  const recount = () => {
    fetch(TASKS_API + "?limit=50", { credentials: "same-origin" })
      .then((answer) => (answer.ok ? (answer.json() as Promise<TasksAnswer>) : null))
      .then((answer) => answer && setCounts({ running: answer.running ?? 0, needYou: answer.needYou ?? 0 }))
      .catch(() => undefined);
  };
  const tasks = counts ?? (listed.state === "read" ? { running: listed.answer.running ?? 0, needYou: listed.answer.needYou ?? 0 } : undefined);
  const signOut = () => {
    fetch(SIGN_OUT_PATH, { method: "POST", credentials: "same-origin" }).finally(() => leave("/"));
  };

  const onTasks = path === TASKS_PATH || taskAsked(path) !== null;
  const readAt = onTasks && tasksRead && (!reading.readAt || tasksRead > reading.readAt) ? tasksRead : reading.readAt;

  const asked = environmentAsked(path);
  const initialize = initializeAsked(path);
  const addressOf = tenantAddressAsked(path);
  const ofTenant = tenantAsked(path);
  const removing = removeTenantAsked(path);
  const leaving = removeComponentAsked(path);
  const ending = removeEnvironmentAsked(path);
  const addingComponent = addComponentAsked(path);
  const changingComponent = changeComponentAsked(path);
  const changing = changeEnvironmentAsked(path);
  const applying = applyAsked(path);
  const closing = removeProjectAsked(path);
  const project = projectAsked(path);
  const proposal = automationAsked(path);
  const adding = addEnvironmentAsked(path);
  const launching = launchAsked(path);
  const standing = ownAddressAsked(path);
  const opens = openAsked(path);
  const closes = closeAsked(path);
  const resource = resourceAsked(path, search);
  const dnsRecord = recordAsked(path, search);
  const task = taskAsked(path);
  const overview: Step = { text: t("place.overview"), path: OVERVIEW_PATH };
  let steps: Step[];
  let screen;
  if (path === PREFERENCES_PATH) {
    steps = [{ text: t("preferences.title") }];
    screen = <Preferences onSignOut={signOut} />;
  } else if (path === CONNECTIONS_PATH) {
    steps = [{ text: t("connections.title") }];
    screen = <Connections reading={reading} search={search} session={session} />;
  } else if (path === TASKS_PATH) {
    steps = [{ text: t("place.tasks") }];
    screen = <Tasks search={search} turn={turn} onCounts={setCounts} onRead={setTasksRead} />;
  } else if (task) {
    steps = [{ text: t("place.tasks"), path: TASKS_PATH }, { text: taskName || t("tasks.task") }];
    screen = <TaskScreen id={task} search={search} turn={turn} onName={setTaskName} onRead={setTasksRead} onMoved={recount} />;
  } else if (path === NEW_PROJECT_PATH) {
    steps = [overview, { text: t("place.new") }];
    screen = <NewProject connections={reading.list} search={search} />;
  } else if (path === COSTS_PATH) {
    steps = [{ text: t("place.costs") }];
    screen = <Costs search={search} turn={turn} />;
  } else if (path === OVERVIEW_PATH) {
    steps = [{ text: t("place.overview") }];
    screen = <Overview connections={reading.list} turn={turn} />;
  } else if (initialize) {
    steps = [
      overview,
      { text: initialize.project, path: projectPath(initialize.project) },
      { text: initialize.environment, path: environmentPath(initialize.project, initialize.environment) },
      { text: t("initialize.place") },
    ];
    screen = <Initialize project={initialize.project} environment={initialize.environment} connections={reading.list} search={search} turn={turn} />;
  } else if (addressOf) {
    steps = [
      overview,
      { text: addressOf.project, path: projectPath(addressOf.project) },
      { text: addressOf.environment, path: environmentPath(addressOf.project, addressOf.environment) },
      { text: addressOf.tenant, path: tenantPath(addressOf.project, addressOf.environment, addressOf.tenant) },
      { text: t("tenant.address.title", { name: addressOf.tenant }) },
    ];
    screen = <TenantAddress {...addressOf} connections={reading.list} search={search} turn={turn} />;
  } else if (removing) {
    steps = [
      overview,
      { text: removing.project, path: projectPath(removing.project) },
      { text: removing.environment, path: environmentPath(removing.project, removing.environment) },
      { text: removing.tenant, path: tenantPath(removing.project, removing.environment, removing.tenant) },
      { text: t("remove") },
    ];
    screen = <RemoveTenant {...removing} connections={reading.list} search={search} turn={turn} />;
  } else if (leaving) {
    steps = [overview, { text: leaving.project, path: projectPath(leaving.project) }, { text: leaving.component }, { text: t("remove") }];
    screen = <RemoveComponent {...leaving} connections={reading.list} search={search} turn={turn} />;
  } else if (changingComponent) {
    steps = [overview, { text: changingComponent.project, path: projectPath(changingComponent.project) }, { text: changingComponent.component }, { text: t("change") }];
    screen = <ChangeComponent {...changingComponent} connections={reading.list} search={search} turn={turn} />;
  } else if (addingComponent) {
    steps = [overview, { text: addingComponent.project, path: projectPath(addingComponent.project) }, { text: t("new.component.add") }];
    screen = <AddComponent {...addingComponent} connections={reading.list} search={search} turn={turn} />;
  } else if (ending) {
    steps = [
      overview,
      { text: ending.project, path: projectPath(ending.project) },
      { text: ending.environment, path: environmentPath(ending.project, ending.environment) },
      { text: t("remove") },
    ];
    screen = <RemoveEnvironment {...ending} connections={reading.list} search={search} turn={turn} />;
  } else if (changing) {
    steps = [
      overview,
      { text: changing.project, path: projectPath(changing.project) },
      { text: changing.environment, path: environmentPath(changing.project, changing.environment) },
      { text: t("change") },
    ];
    screen = <ChangeEnvironment {...changing} connections={reading.list} search={search} turn={turn} />;
  } else if (applying) {
    steps = [
      overview,
      { text: applying.project, path: projectPath(applying.project) },
      { text: applying.environment, path: environmentPath(applying.project, applying.environment) },
      { text: t("apply") },
    ];
    screen = <ApplyChange {...applying} connections={reading.list} search={search} turn={turn} />;
  } else if (opens || closes) {
    const at = (opens ?? closes)!;
    steps = [
      overview,
      { text: at.project, path: projectPath(at.project) },
      { text: at.environment, path: environmentPath(at.project, at.environment) },
      { text: t(opens ? "open" : "close") },
    ];
    const Page = opens ? OpenAddress : CloseAddress;
    screen = <Page {...at} connections={reading.list} search={search} turn={turn} />;
  } else if (closing !== null) {
    // Before the screen of an environment: this address is the one of the removal.
    steps = [overview, { text: closing, path: projectPath(closing) }, { text: t("remove") }];
    screen = <RemoveProject project={closing} connections={reading.list} search={search} turn={turn} />;
  } else if (ofTenant) {
    steps = [
      overview,
      { text: ofTenant.project, path: projectPath(ofTenant.project) },
      { text: ofTenant.environment, path: environmentPath(ofTenant.project, ofTenant.environment) },
      { text: ofTenant.tenant },
    ];
    screen = <Tenant {...ofTenant} turn={turn} />;
  } else if (asked) {
    steps = [overview, { text: asked.project, path: projectPath(asked.project) }, { text: asked.environment }];
    screen = <Environment project={asked.project} environment={asked.environment} connections={reading.list} search={search} turn={turn} />;
  } else if (path === NOT_MANAGED_PATH) {
    steps = [{ text: t("place.notManaged") }];
    screen = <NotManaged turn={turn} />;
  } else if (path === PLATFORM_PATH) {
    steps = [{ text: t("place.platform") }];
    screen = <Platform turn={turn} search={search} />;
  } else if (path === PLATFORM_CREATE_PATH) {
    steps = [{ text: t("place.platform"), path: PLATFORM_PATH }, { text: t("platform.place.create") }];
    screen = <CreatePlatform connections={reading.list} search={search} turn={turn} />;
  } else if (path === PLATFORM_TURN_ON_PATH) {
    steps = [{ text: t("place.platform"), path: PLATFORM_PATH }, { text: t("platform.place.turnOn") }];
    screen = <TurnOn connections={reading.list} search={search} turn={turn} />;
  } else if (path === PLATFORM_START_PATH) {
    steps = [{ text: t("place.platform"), path: PLATFORM_PATH }, { text: t("platform.start") }];
    screen = <AutomaticStart connections={reading.list} search={search} turn={turn} />;
  } else if (path === PLATFORM_COPY_PATH) {
    steps = [{ text: t("place.platform"), path: PLATFORM_PATH }, { text: t("platform.place.copy") }];
    screen = <CreateCopy connections={reading.list} search={search} />;
  } else if (path === DOMAIN_PATH) {
    steps = [{ text: t("place.domain") }];
    screen = <Domain turn={turn} />;
  } else if (dnsRecord) {
    // A DNS record sits under Domain.
    steps = [{ text: t("place.domain"), path: DOMAIN_PATH }, { text: dnsRecord.name || t("domain.record") }];
    screen = <DomainRecord id={dnsRecord.id} name={dnsRecord.name} turn={turn} />;
  } else if (resource) {
    // The path follows where the resource sits.
    steps =
      resource.place === "platform"
        ? [{ text: t("place.platform"), path: PLATFORM_PATH }, { text: shortName(resource.id) }]
        : resource.place
      ? [
          overview,
          { text: resource.place.project, path: projectPath(resource.place.project) },
          { text: resource.place.environment, path: environmentPath(resource.place.project, resource.place.environment) },
          { text: shortName(resource.id) },
        ]
      : [{ text: t("place.notManaged"), path: NOT_MANAGED_PATH }, { text: shortName(resource.id) }];
    screen = <Resource box={resource.box} id={resource.id} turn={turn} />;
  } else if (proposal !== null) {
    steps = [overview, { text: proposal, path: projectPath(proposal) }, { text: t("automation.title") }];
    screen = <ProposeAutomation project={proposal} connections={reading.list} search={search} turn={turn} />;
  } else if (adding !== null) {
    steps = [overview, { text: adding.project, path: projectPath(adding.project) }, { text: t("project.add") }];
    screen = <AddEnvironment project={adding.project} connections={reading.list} search={search} turn={turn} />;
  } else if (standing !== null) {
    steps = [overview, { text: standing, path: projectPath(standing) }, { text: t("launch"), path: launchPath(standing) }, { text: t("launch.address") }];
    screen = <OwnAddress project={standing} connections={reading.list} search={search} turn={turn} />;
  } else if (launching !== null) {
    steps = [overview, { text: launching, path: projectPath(launching) }, { text: t("launch") }];
    screen = <Launch project={launching} connections={reading.list} search={search} turn={turn} />;
  } else if (project !== null) {
    steps = [overview, { text: project }];
    screen = <Project project={project} turn={turn} />;
  } else {
    // Below the Overview nothing exists yet: the path leads back to it.
    steps = [overview, { text: t("place.unknown") }];
    screen = <Arriving heading="place.unknown" detail="place.unknown.detail" />;
  }

  return (
    <Frame path={path} steps={steps} connections={reading.list ?? []} readAt={readAt} reading={turn > 0 && (held || reading.busy)} onReadAgain={readAgain} tasks={tasks}>
      {screen}
    </Frame>
  );
}

function Arriving({ heading, detail }: { heading: TextKey; detail: TextKey }) {
  const { t } = useI18n();
  return (
    <main className="frame-place">
      <h1>{t(heading)}</h1>
      <p>{t(detail)}</p>
    </main>
  );
}
