import { cloneElement, useEffect, useId, useRef, useState, type ReactElement, type ReactNode } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { CONNECTIONS_API, CONNECTIONS_PATH, backFrom, type Connection } from "./Connections";
import { Before, type Plan } from "./Before";
import { WhyNot } from "./WhyNot";
import { heldBy, type Failed, type Refusal } from "./starting";
import "./resource.css";
import "./tasks.css";
import "./newproject.css";

// The wizard that creates a project from scratch (docs/layout.md, screen
// 14, "Steps (a wizard)", "Choices in a form" and "Before it starts").
// Nothing is created before "Create" on the last step.
export const NEW_PROJECT_PATH = "/console/new";
export const PROJECTS_CHECK_API = "/api/projects/check";
export const TASKS_PLAN_API = "/api/tasks/plan";
const TASKS_API = "/api/tasks";
const TASKS_PATH = "/console/tasks";
const OVERVIEW_PATH = "/console";
const KIND = "new project";
// What was typed is kept in the browser while the wizard is open: raising
// the access sends the operator to the vendor and back.
export const DRAFT_KEY = "aleogr.newProject";

const STEPS = ["project", "repository", "components", "environments", "review", "confirm"] as const;
const REVIEW = 4;
const CONFIRM = 5;

type Kind = "service" | "job" | "static";
type Address = "main" | "path" | "host" | "none";
export type Component = {
  name: string;
  kind: Kind;
  path: string;
  version: string;
  address: Address;
  public: boolean;
  database: boolean;
  schedule: string;
};
export type Env = { name: string; region: string; source: "latest" | "promoted"; from: string; confirm: boolean; alias: boolean };
export type Draft = {
  step: number;
  displayName: string;
  name: string;
  nameSet: boolean;
  test: boolean;
  database: boolean;
  repoName: string;
  repoSet: boolean;
  description: string;
  private: boolean;
  merge: "squash" | "mergeCommit" | "rebase";
  deleteBranch: boolean;
  issues: boolean;
  wiki: boolean;
  projects: boolean;
  components: Component[];
  environments: Env[];
  publicYes: boolean;
  // The wizard left for the vendor to raise the access, and starts the
  // task when it is back.
  starting?: boolean;
};

// Where the shared instance is: an environment that uses it runs there too.
export const REGION = "us-central1";
export const GO = "1.24";
const dev = (): Env => ({ name: "dev", region: REGION, source: "latest", from: "", confirm: false, alias: false });

export const emptyDraft = (): Draft => ({
  step: 0,
  displayName: "",
  name: "",
  nameSet: false,
  test: false,
  database: false,
  repoName: "",
  repoSet: false,
  description: "",
  private: true,
  merge: "squash",
  deleteBranch: true,
  issues: true,
  wiki: false,
  projects: false,
  components: [{ name: "web", kind: "service", path: "web", version: GO, address: "main", public: false, database: false, schedule: "" }],
  environments: [dev()],
  publicYes: false,
});

// A short name from a name as people write it: "Loja do Bairro" -> "lojadobairro".
export function shortFrom(text: string): string {
  return text
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]/g, "")
    .replace(/^[0-9]+/, "")
    .slice(0, 14);
}

const SHORT = /^[a-z][a-z0-9]{2,13}$/;
const REPOSITORY = /^[A-Za-z0-9._-]{1,100}$/;
// The name of the box in the cloud is limited (docs/naming.md).
const TOGETHER = 17;

// Why an environment cannot have this name, or nothing (docs/naming.md):
// the rest of the project is what it may not repeat.
export function wrongEnvironment(
  name: string,
  rest: { project: string; components: string[]; tenants: string[]; environments: string[] },
): { key: TextKey; values?: Record<string, string | number> } | null {
  if (name.length > 14) return { key: "new.name.long", values: { count: name.length } };
  if (!SHORT.test(name)) return { key: "new.name.bad" };
  if (name === "prd") return { key: "new.environment.prd" };
  if (["shared", "aleogr", "remove"].includes(name)) return { key: "new.name.never" };
  if (rest.environments.includes(name)) return { key: "environment.add.there", values: { name } };
  if (name === rest.project) return { key: "new.environment.isProject" };
  if (rest.components.includes(name)) return { key: "new.environment.isComponent" };
  if (rest.tenants.includes(name)) return { key: "new.environment.isTenant" };
  const count = rest.project.length + name.length;
  if (count > TOGETHER) return { key: "new.environment.together", values: { project: rest.project, count, max: TOGETHER } };
  return null;
}

// Whether the rest of an environment is filled enough to go on.
export const environmentFilled = (e: Env, database: boolean): boolean =>
  (database ? e.region.trim() === REGION : e.region.trim() !== "") && (e.source === "latest" || (e.from !== "" && e.from !== e.name));

// A new environment beside the ones there are: promoted from the one that
// always runs the newest version, when there is one.
export function newEnvironment(beside: { name: string; latest: boolean }[]): Env {
  const from = (beside.find((e) => e.latest && e.name === "dev") ?? beside.find((e) => e.latest && e.name !== ""))?.name ?? "";
  return { name: "", region: REGION, source: from ? "promoted" : "latest", from, confirm: false, alias: false };
}

const restOf = (d: Draft, at: number) => ({
  project: d.name,
  components: d.components.map((c) => c.name),
  tenants: [],
  environments: d.environments.filter((_, i) => i !== at).map((e) => e.name),
});

const isShort = (name: string, never: string[]) => SHORT.test(name) && !never.includes(name);

// The project file as it will be written (docs/project-config.md): every
// choice is in it, the defaults too.
export function compose(d: Draft, owner: string): Record<string, unknown> {
  return {
    version: 1,
    name: d.name,
    displayName: d.displayName.trim(),
    test: d.test,
    repo: {
      provider: "github",
      owner,
      name: d.repoName,
      visibility: d.private ? "private" : "public",
      description: d.description.trim(),
      topics: [],
      settings: { merge: d.merge, deleteBranchOnMerge: d.deleteBranch, issues: d.issues, wiki: d.wiki, projects: d.projects },
    },
    cloud: { provider: "gcp" },
    database: d.database ? { provider: "gcp-cloud-sql" } : null,
    registry: { provider: "gcp-artifact-registry" },
    components: d.components.map((c) => {
      const database = d.database && c.database ? "project" : "none";
      if (c.kind === "static") {
        return { name: c.name, kind: c.kind, path: c.path, address: c.address === "none" ? "path" : c.address, public: c.public };
      }
      if (c.kind === "job") {
        return { name: c.name, kind: c.kind, stack: "go", version: c.version, path: c.path, schedule: c.schedule.trim() || null, database };
      }
      return { name: c.name, kind: c.kind, stack: "go", version: c.version, path: c.path, address: c.address, database, public: c.public };
    }),
    environments: d.environments.map((e) => ({
      name: e.name,
      region: e.region.trim(),
      versions: e.source === "promoted" ? { source: "promoted", from: e.from, confirm: e.confirm } : { source: "latest" },
      database: d.database ? { instance: "shared" } : null,
      access: "closed",
      address: { kind: "aleogr" },
      alias: e.alias,
      tenants: [],
    })),
  };
}

// Whether a step is filled enough to go on. The service checks the whole
// file before the last step and says what is wrong in its own words.
function filled(d: Draft, step: number): boolean {
  switch (step) {
    case 0:
      return d.displayName.trim() !== "" && isShort(d.name, ["dev", "prd", "shared", "aleogr"]);
    case 1:
      return REPOSITORY.test(d.repoName) && d.repoName !== "." && d.repoName !== "..";
    case 2:
      return d.components.length > 0 && d.components.every((c) => isShort(c.name, ["dev", "prd"]) && c.path !== "" && (c.kind === "static" || c.version.trim() !== ""));
    case 3:
      return (
        d.environments.length > 0 &&
        d.environments.every((e, at) => !wrongEnvironment(e.name, restOf(d, at)) && environmentFilled(e, d.database))
      );
    default:
      return true;
  }
}

// Whether the browser came to this page by reading it again or by its own
// back and forward. A browser that does not say is taken as having done so.
function resumedHere(): boolean {
  try {
    const [here] = window.performance.getEntriesByType("navigation") as PerformanceNavigationTiming[];
    return !here || here.type === "reload" || here.type === "back_forward";
  } catch {
    return true;
  }
}

// What was typed survives reading the page again and the trip to the vendor
// that raises the access. Opening the wizard again starts it empty.
function load(resumed: boolean): Draft {
  try {
    const kept = window.sessionStorage.getItem(DRAFT_KEY);
    if (kept) {
      const draft = { ...emptyDraft(), ...(JSON.parse(kept) as Draft) };
      if (resumed || draft.starting) return draft;
      window.sessionStorage.removeItem(DRAFT_KEY);
    }
  } catch {
    // Nothing kept, or nothing readable: the wizard starts empty.
  }
  return emptyDraft();
}

function keep(d: Draft | null) {
  try {
    if (d) window.sessionStorage.setItem(DRAFT_KEY, JSON.stringify(d));
    else window.sessionStorage.removeItem(DRAFT_KEY);
  } catch {
    // A browser that keeps nothing still runs the wizard.
  }
}

type Free = { free?: boolean; why?: string };
type Checked = { state: "idle" | "asking" | "unread" } | { state: "read"; name?: Free; repository?: Free };

// Asks the service whether the names are free, a moment after the last key.
function useFree(query: string, wait: number): Checked {
  const [checked, setChecked] = useState<Checked>({ state: "idle" });
  useEffect(() => {
    if (!query) return setChecked({ state: "idle" });
    let current = true;
    setChecked({ state: "asking" });
    const timer = setTimeout(() => {
      fetch(`${PROJECTS_CHECK_API}?${query}`, { credentials: "same-origin" })
        .then((answer) => (answer.ok ? (answer.json() as Promise<{ name?: Free; repository?: Free }>) : null))
        .then((body) => current && setChecked(body ? { state: "read", ...body } : { state: "unread" }))
        .catch(() => current && setChecked({ state: "unread" }));
    }, wait);
    return () => {
      current = false;
      clearTimeout(timer);
    };
  }, [query, wait]);
  return checked;
}

type Planned = { state: "asking" | "unread" } | { state: "refused"; detail: string } | { state: "read"; plan: Plan };

function Tip({ text }: { text: string }) {
  const { t } = useI18n();
  return (
    <span className="tasks-tip">
      <button type="button" aria-label={t("tasks.tip")} aria-description={text}>
        <span aria-hidden="true">{t("tasks.tip.sign")}</span>
      </button>
      <span role="tooltip">{text}</span>
    </span>
  );
}

// A choice between yes and no: its name and a short explanation on the
// left, the switch at the right end.
export function Switch({
  name,
  about,
  on,
  onChange,
  warning,
}: {
  name: string;
  about?: string;
  on: boolean;
  onChange: (on: boolean) => void;
  warning?: string;
}) {
  return (
    <label className={`new-switch${warning ? " new-switch-warning" : ""}`}>
      <span className="new-switch-text">
        <strong>{name}</strong>
        {about && <span>{about}</span>}
        {warning && (
          <span className="new-warning" role="alert">
            {warning}
          </span>
        )}
      </span>
      <input type="checkbox" role="switch" checked={on} onChange={(e) => onChange(e.target.checked)} />
    </label>
  );
}

// A choice among named options: a row, one of them marked. An option may
// explain itself in a card that shows with the cursor or the keyboard on it.
function Options<T extends string>({
  name,
  value,
  options,
  onChange,
}: {
  name: string;
  value: T;
  options: { value: T; text: string; tip?: string }[];
  onChange: (v: T) => void;
}) {
  return (
    <div className="new-options" role="radiogroup" aria-label={name}>
      {options.map((o) => (
        <span key={o.value} className="new-option">
          <button type="button" role="radio" aria-checked={o.value === value} aria-description={o.tip} onClick={() => onChange(o.value)}>
            {o.text}
          </button>
          {o.tip && <span role="tooltip">{o.tip}</span>}
        </span>
      ))}
    </div>
  );
}

// A field: its label on the left, with a tip beside it; the field and the
// note under it on the right. The tip stays outside the label, so the
// label names only the field.
export function Field({ label, tip, children, note }: { label: string; tip?: string; children: ReactElement<{ id?: string }>; note?: ReactNode }) {
  const id = useId();
  return (
    <div className="new-row">
      <span className="new-label">
        <label htmlFor={id}>{label}</label> {tip && <Tip text={tip} />}
      </span>
      <div className="new-value">
        {cloneElement(children, { id })}
        {note}
      </div>
    </div>
  );
}

// A row whose right side is not one field: options, switches.
export function Row({ label, tip, children }: { label: string; tip?: string; children: ReactNode }) {
  return (
    <div className="new-row">
      <span className="new-label">
        {label} {tip && <Tip text={tip} />}
      </span>
      <div className="new-value">{children}</div>
    </div>
  );
}

// What the operator says of an environment: the same fields in the wizard
// and in "Add environment" (docs/layout.md).
export function EnvironmentFields({
  project,
  value: e,
  others,
  wrong,
  database,
  aliasOf = "",
  aliasTo = "",
  onChange,
}: {
  project: string;
  value: Env;
  others: string[];
  wrong: ReturnType<typeof wrongEnvironment>;
  database: boolean;
  // The environment that has the clean alias and keeps it.
  aliasOf?: string;
  // The domain it sends the visitor to instead.
  aliasTo?: string;
  onChange: (change: Partial<Env>) => void;
}) {
  const { t } = useI18n();
  return (
    <>
      <Field
        label={t("new.environment.name")}
        note={
          <>
            <span className="new-note">{t("new.name.note")}</span>
            {e.name !== "" && wrong && (
              <span className="new-warning" role="alert">
                {t(wrong.key, wrong.values)}
              </span>
            )}
          </>
        }
      >
        <input type="text" value={e.name} autoCapitalize="none" autoComplete="off" spellCheck={false} onChange={(ev) => onChange({ name: ev.target.value.trim() })} />
      </Field>
      <Field
        label={t("new.region")}
        tip={t("new.region.tip")}
        note={
          database &&
          e.region.trim() !== REGION && (
            <span className="new-warning" role="alert">
              {t("new.region.shared", { region: REGION })}
            </span>
          )
        }
      >
        <input type="text" value={e.region} spellCheck={false} onChange={(ev) => onChange({ region: ev.target.value })} />
      </Field>
      <EnvironmentVersions project={project} value={e} others={others} aliasOf={aliasOf} aliasTo={aliasTo} onChange={onChange} />
    </>
  );
}

// What of an environment can change after it is made ("Change", too): where
// its versions come from, whether each asks for a yes, and the alias.
export function EnvironmentVersions({
  project,
  value: e,
  others,
  aliasOf = "",
  aliasTo = "",
  onlyPromoted = false,
  onChange,
}: {
  project: string;
  value: Env;
  others: string[];
  aliasOf?: string;
  // The domain the clean alias sends the visitor to, once the project is
  // open there: no environment has it then, and it is not asked.
  aliasTo?: string;
  // prd: it receives only promoted versions, each with its own yes.
  onlyPromoted?: boolean;
  onChange: (change: Partial<Env>) => void;
}) {
  const { t } = useI18n();
  return (
    <>
      <Row label={t("new.versions")} tip={t("new.versions.tip")}>
        {onlyPromoted ? (
          <span className="new-fixed">{t("new.versions.promoted")}</span>
        ) : (
          <Options
            name={t("new.versions")}
            value={e.source}
            onChange={(source) => onChange(source === "promoted" ? { source, from: e.from || others[0] || "" } : { source, from: "", confirm: false })}
            options={[
              { value: "latest", text: t("new.versions.latest") },
              { value: "promoted", text: t("new.versions.promoted") },
            ]}
          />
        )}
      </Row>
      {e.source === "promoted" && (
        <>
          <Field label={t("new.versions.fromWhich")}>
            <select value={e.from} onChange={(ev) => onChange({ from: ev.target.value })}>
              {!others.includes(e.from) && <option value="">{t("new.versions.choose")}</option>}
              {others.map((name) => (
                <option key={name} value={name}>
                  {name}
                </option>
              ))}
            </select>
          </Field>
          {onlyPromoted ? (
            <Row label={t("new.versions.confirm")}>
              <span className="new-fixed">{t("new.versions.confirm.always")}</span>
            </Row>
          ) : (
            <div className="new-switches">
              <Switch name={t("new.versions.confirm")} about={t("new.versions.confirm.about")} on={e.confirm} onChange={(confirm) => onChange({ confirm })} />
            </div>
          )}
        </>
      )}
      {!aliasTo && (
        <div className="new-switches">
          <Switch
            name={t("new.alias")}
            about={t("new.alias.about", { name: project })}
            on={e.alias}
            onChange={(alias) => onChange({ alias })}
            warning={e.alias && aliasOf ? t("new.alias.taken", { name: aliasOf }) : undefined}
          />
        </div>
      )}
    </>
  );
}

// What the operator says of a component: the same fields in the wizard and
// in "Add component" (docs/layout.md).
export function ComponentFields({
  value: c,
  database,
  wrong,
  mainOf,
  onChange,
}: {
  value: Component;
  database: boolean;
  // Why it cannot have this name.
  wrong?: { key: TextKey; values?: Record<string, string | number> } | null;
  mainOf?: string;
  onChange: (change: Partial<Component>) => void;
}) {
  const { t } = useI18n();
  return (
    <>
      <Field
        label={t("new.component.name")}
        note={
          wrong !== undefined && (
            <>
              <span className="new-note">{t("new.name.note")}</span>
              {c.name !== "" && wrong && (
                <span className="new-warning" role="alert">
                  {t(wrong.key, wrong.values)}
                </span>
              )}
            </>
          )
        }
      >
        <input
          type="text"
          value={c.name}
          spellCheck={false}
          onChange={(e) => onChange({ name: e.target.value, path: c.path === c.name ? e.target.value : c.path })}
        />
      </Field>
      <Row label={t("new.kind")}>
        <Options
          name={t("new.kind")}
          value={c.kind}
          onChange={(kind) => onChange({ kind, address: kind === "static" && c.address === "none" ? "path" : c.address })}
          options={(["service", "job", "static"] as const).map((k) => ({ value: k, text: t(`new.kind.${k}` as TextKey) }))}
        />
        <span className="new-note">{t(`new.kind.${c.kind}.about` as TextKey)}</span>
      </Row>
      <Field label={t("new.folder")} tip={t("new.folder.tip")}>
        <input type="text" value={c.path} spellCheck={false} onChange={(e) => onChange({ path: e.target.value })} />
      </Field>
      <ComponentProperties value={c} database={database} mainOf={mainOf} onChange={onChange} />
    </>
  );
}

// What of a component can change after it is made ("Change", too): its name,
// its kind and its folder do not.
export function ComponentProperties({
  value: c,
  database,
  mainOf = "",
  onChange,
}: {
  value: Component;
  database: boolean;
  // The component that has the main address and keeps it.
  mainOf?: string;
  onChange: (change: Partial<Component>) => void;
}) {
  const { t } = useI18n();
  return (
    <>
      {c.kind !== "static" && (
        <Field label={t("new.language")}>
          <input type="text" value={c.version} spellCheck={false} onChange={(e) => onChange({ version: e.target.value })} />
        </Field>
      )}
      {c.kind !== "job" && (
        <Row label={t("new.address")} tip={t("new.address.tip")}>
          <Options
            name={t("new.address")}
            value={c.address}
            onChange={(address) => onChange({ address })}
            options={(c.kind === "static" ? (["main", "path", "host"] as const) : (["main", "path", "host", "none"] as const)).map((a) => ({
              value: a,
              text: t(`new.address.${a}` as TextKey),
            }))}
          />
          {c.address === "main" && mainOf && (
            <span className="new-warning" role="alert">
              {t("component.main.taken", { name: mainOf })}
            </span>
          )}
        </Row>
      )}
      {c.kind === "job" && (
        <Field label={t("new.schedule")} tip={t("new.schedule.tip")}>
          <input type="text" value={c.schedule} spellCheck={false} onChange={(e) => onChange({ schedule: e.target.value })} />
        </Field>
      )}
      <div className="new-switches">
        {c.kind !== "job" && (
          <Switch
            name={t("new.public")}
            about={t("new.public.about")}
            on={c.public}
            onChange={(on) => onChange({ public: on })}
            warning={c.public ? t("new.public.warning") : undefined}
          />
        )}
        {c.kind !== "static" && database && (
          <Switch name={t("new.component.database")} about={t("new.component.database.about")} on={c.database} onChange={(on) => onChange({ database: on })} />
        )}
      </div>
    </>
  );
}

export function NewProject({
  connections,
  search = "",
  wait = 400,
  leave = (to) => window.location.assign(to),
  resumed,
}: {
  connections: Connection[] | null;
  search?: string;
  wait?: number;
  leave?: (to: string) => void;
  resumed?: boolean;
}) {
  const { t } = useI18n();
  const [d, setD] = useState<Draft>(() => load(resumed ?? resumedHere()));
  const [open, setOpen] = useState<{ list: "components" | "environments"; at: number } | null>(null);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState<Failed | null>(null);
  const [planned, setPlanned] = useState<Planned>({ state: "asking" });
  const set = (change: Partial<Draft>) => setD((was) => ({ ...was, ...change }));
  useEffect(() => keep(d), [d]);

  const github = connections?.find((c) => c.vendor === "github");
  const owner = github?.status === "connected" ? (github.account ?? "") : "";
  const file = compose(d, owner);
  const sent = JSON.stringify({ kind: KIND, input: { file, public: !d.private && d.publicYes } });

  const nameQuery = d.step === 0 && filled(d, 0) ? `name=${encodeURIComponent(d.name)}` : "";
  const repoQuery = d.step === 1 && filled(d, 1) && owner ? `owner=${encodeURIComponent(owner)}&repository=${encodeURIComponent(d.repoName)}` : "";
  const free = useFree(nameQuery || repoQuery, wait);
  const taken = free.state === "read" && ((d.step === 0 && free.name?.free === false) || (d.step === 1 && free.repository?.free === false));

  // On the last step the service lays the task out: what it will do, and
  // whether the file follows the design.
  useEffect(() => {
    if (d.step !== CONFIRM || !owner) return;
    let current = true;
    setPlanned({ state: "asking" });
    fetch(TASKS_PLAN_API, { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: sent })
      .then((answer) =>
        Promise.resolve()
          .then(() => answer.json())
          .catch(() => ({}))
          .then((body: Plan & { detail?: string }) => {
            if (!current) return;
            if (answer.ok) setPlanned({ state: "read", plan: body });
            else if (answer.status === 400) setPlanned({ state: "refused", detail: body.detail ?? "" });
            else setPlanned({ state: "unread" });
          }),
      )
      .catch(() => current && setPlanned({ state: "unread" }));
    return () => {
      current = false;
    };
  }, [d.step, sent, owner]);

  const start = () => {
    setBusy(true);
    setFailed(null);
    fetch(TASKS_API, { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: sent })
      .then((answer) =>
        Promise.resolve()
          .then(() => answer.json())
          .catch(() => ({}))
          .then((body: Refusal) => {
            if (answer.status === 201 && body.id) {
              keep(null);
              return leave(`${TASKS_PATH}/${encodeURIComponent(body.id)}`);
            }
            setBusy(false);
            if (answer.status === 409 && body.error === "needs write") {
              // The access goes up for this task; the vendor sends the
              // browser back here, and the task starts then.
              keep({ ...d, starting: true });
              return leave(`${CONNECTIONS_API}/github/raise?for=task&back=${encodeURIComponent(NEW_PROJECT_PATH)}`);
            }
            if (answer.status === 409) return setFailed(heldBy(body) ?? { key: "new.failed.connection", link: true });
            if (answer.status === 400) return setFailed({ key: "new.failed.invalid", detail: body.detail });
            setFailed({ key: "new.failed" });
          }),
      )
      .catch(() => {
        setBusy(false);
        setFailed({ key: "new.failed" });
      });
  };

  // Back from the vendor: with the access raised the task starts; without
  // it the wizard says so and nothing was created.
  const returned = useRef(false);
  useEffect(() => {
    if (returned.current || !d.starting || connections === null) return;
    returned.current = true;
    const back = backFrom(search);
    set({ starting: false, step: CONFIRM });
    if (back?.vendor === "github" && back.how === "raised") start();
    else if (back) setFailed({ key: back.how === "cancelled" ? "new.failed.cancelled" : "new.failed.raise" });
    // Once, when the connections are known.
  }, [connections]);

  const cancel = () => {
    keep(null);
    leave(OVERVIEW_PATH);
  };

  if (connections !== null && !owner) {
    return (
      <main className="resource new">
        <h1>{t("new.title")}</h1>
        <p className="resource-note" role="alert">
          {t("new.needsGitHub")} <a href={CONNECTIONS_PATH}>{t("frame.warning.link")}</a>
        </p>
      </main>
    );
  }

  const changeComponent = (at: number, change: Partial<Component>) =>
    set({ components: d.components.map((c, i) => (i === at ? { ...c, ...change } : c)) });
  const addEnv = (e: Env) => {
    set({ environments: [...d.environments, e] });
    setOpen({ list: "environments", at: d.environments.length });
  };
  const said = (f: Free | undefined, what: "name" | "repository") =>
    free.state === "asking" ? (
      <span className="new-note">{t("new.free.asking")}</span>
    ) : free.state === "unread" ? (
      <span className="new-note">{t("new.free.unread")}</span>
    ) : free.state === "read" && f ? (
      f.free ? (
        <span className="new-note new-free">{t("new.free.yes")}</span>
      ) : (
        <span className="new-warning" role="alert">
          {f.why || t(`new.free.no.${what}` as TextKey)}
        </span>
      )
    ) : null;

  const kindText = (k: Kind) => t(`new.kind.${k}` as TextKey);
  // What a card says of a component and of an environment, line by line.
  const head = (c: Component) => [c.name || t("new.unnamed"), kindText(c.kind), c.kind === "static" ? "" : t("new.go", { version: c.version })].filter(Boolean).join(" · ");
  const lines = (c: Component) => [
    [
      t("new.folder.is", { folder: c.path }),
      c.kind === "job"
        ? c.schedule.trim() || t("new.schedule.none")
        : t("new.address.is", { address: t(`new.address.${c.address === "none" && c.kind === "static" ? "path" : c.address}` as TextKey) }),
    ].join(" · "),
    c.kind !== "static" && d.database && c.database ? t("new.component.database") : "",
    c.kind !== "job" && c.public ? t("new.public") : "",
  ].filter(Boolean);
  const linesEnv = (e: Env) => [
    e.source === "latest" ? t("new.versions.always") : t("new.versions.from", { from: e.from }),
    `${t("new.closed")} · ${d.name}-${e.name}.aleogr.dev`,
    `${d.database ? t("new.database.shared") : t("new.database.none")} · ${e.region}`,
    e.alias ? t("new.alias.here") : "",
  ].filter(Boolean);
  const about = (c: Component) => [kindText(c.kind), ...lines(c)].join(" · ");
  const aboutEnv = (e: Env) => linesEnv(e).join(" · ");

  let body: ReactNode;
  if (d.step === 0) {
    body = (
      <>
        <Field label={t("new.displayName")} note={<span className="new-note">{t("new.displayName.note")}</span>}>
          <input
            type="text"
            value={d.displayName}
            onChange={(e) => {
              const displayName = e.target.value;
              const name = d.nameSet ? d.name : shortFrom(displayName);
              set({ displayName, name, repoName: d.repoSet ? d.repoName : name });
            }}
          />
        </Field>
        <Field
          label={t("new.name")}
          tip={t("new.name.tip")}
          note={
            <>
              <span className="new-note">{t("new.name.note")}</span>
              {d.name !== "" && !filled({ ...d, displayName: "-" }, 0) ? (
                <span className="new-warning" role="alert">
                  {SHORT.test(d.name) ? t("new.name.never") : d.name.length > 14 ? t("new.name.long", { count: d.name.length }) : t("new.name.bad")}
                </span>
              ) : (
                said(free.state === "read" ? free.name : undefined, "name")
              )}
            </>
          }
        >
          <input
            type="text"
            value={d.name}
            spellCheck={false}
            onChange={(e) => set({ name: e.target.value, nameSet: true, repoName: d.repoSet ? d.repoName : e.target.value })}
          />
        </Field>
        <Row label={t("new.options")}>
          <div className="new-switches">
            <Switch name={t("new.test")} about={t("new.test.about")} on={d.test} onChange={(test) => set({ test })} />
            <Switch name={t("new.database")} about={t("new.database.about")} on={d.database} onChange={(database) => set({ database })} />
          </div>
        </Row>
      </>
    );
  } else if (d.step === 1) {
    body = (
      <>
        <Field label={t("new.vendorOwner")} note={<span className="new-note">{t("new.vendorOwner.note")}</span>}>
          <input type="text" readOnly value={`${t("connections.vendor.github")} · ${owner}`} />
        </Field>
        <Field
          label={t("new.repository.name")}
          note={
            <>
              {!d.repoSet && <span className="new-note">{t("new.repository.suggested")}</span>}
              {said(free.state === "read" ? free.repository : undefined, "repository")}
            </>
          }
        >
          <input type="text" value={d.repoName} spellCheck={false} onChange={(e) => set({ repoName: e.target.value, repoSet: true })} />
        </Field>
        <Field label={t("new.description")}>
          <input type="text" value={d.description} onChange={(e) => set({ description: e.target.value })} />
        </Field>
        <Row label={t("new.settings")} tip={t("new.settings.tip")}>
          <Options
            name={t("new.merge")}
            value={d.merge}
            onChange={(merge) => set({ merge })}
            options={[
              { value: "squash", text: t("new.merge.squash"), tip: t("new.merge.squash.tip") },
              { value: "mergeCommit", text: t("new.merge.mergeCommit"), tip: t("new.merge.mergeCommit.tip") },
              { value: "rebase", text: t("new.merge.rebase"), tip: t("new.merge.rebase.tip") },
            ]}
          />
          <div className="new-switches">
          <Switch
            name={t("new.private")}
            about={t("new.private.about")}
            on={d.private}
            onChange={(on) => set({ private: on, publicYes: false })}
            warning={d.private ? undefined : t("new.private.warning")}
          />
            <Switch name={t("new.deleteBranch")} about={t("new.deleteBranch.about")} on={d.deleteBranch} onChange={(deleteBranch) => set({ deleteBranch })} />
            <Switch name={t("new.issues")} about={t("new.issues.about")} on={d.issues} onChange={(issues) => set({ issues })} />
            <Switch name={t("new.wiki")} about={t("new.wiki.about")} on={d.wiki} onChange={(wiki) => set({ wiki })} />
            <Switch name={t("new.projects")} about={t("new.projects.about")} on={d.projects} onChange={(projects) => set({ projects })} />
          </div>
        </Row>
      </>
    );
  } else if (d.step === 2) {
    body = (
      <ul className="new-cards">
        {d.components.map((c, at) => {
          const isOpen = open?.list === "components" && open.at === at;
          return (
            <li key={at} className={`new-card${isOpen ? " new-card-open" : ""}`}>
              <div className="new-card-head">
                <button type="button" className="new-card-name" aria-expanded={isOpen} onClick={() => setOpen(isOpen ? null : { list: "components", at })}>
                  <strong>{head(c)}</strong>
                  {lines(c).map((line, n) => (
                    <span key={n}>{line}</span>
                  ))}
                </button>
                {d.components.length > 1 && (
                  <button type="button" className="new-text" onClick={() => (set({ components: d.components.filter((_, i) => i !== at) }), setOpen(null))}>
                    {t("new.remove")}
                  </button>
                )}
              </div>
              {isOpen && (
                <div className="new-card-body">
                  <ComponentFields value={c} database={d.database} onChange={(change) => changeComponent(at, change)} />
                </div>
              )}
            </li>
          );
        })}
        <li>
          <button
            type="button"
            className="new-dashed"
            onClick={() => {
              set({
                components: [...d.components, { name: "", kind: "service", path: "", version: GO, address: "path", public: false, database: d.database, schedule: "" }],
              });
              setOpen({ list: "components", at: d.components.length });
            }}
          >
            <span aria-hidden="true">{t("new.plus")}</span> {t("new.component.add")}
          </button>
        </li>
      </ul>
    );
  } else if (d.step === 3) {
    body = (
      <>
        <ul className="new-cards">
          {d.environments.map((e, at) => {
            const isOpen = open?.list === "environments" && open.at === at;
            const others = d.environments.filter((_, i) => i !== at).map((x) => x.name).filter(Boolean);
            return (
              <li key={at} className={`new-card${isOpen ? " new-card-open" : ""}`}>
                <div className="new-card-head">
                  <button type="button" className="new-card-name" aria-expanded={isOpen} onClick={() => setOpen(isOpen ? null : { list: "environments", at })}>
                    <strong>{e.name || t("new.unnamed")}</strong>
                    {linesEnv(e).map((line, n) => (
                      <span key={n}>{line}</span>
                    ))}
                  </button>
                  {d.environments.length > 1 && (
                    <button type="button" className="new-text" onClick={() => (set({ environments: d.environments.filter((_, i) => i !== at) }), setOpen(null))}>
                      {t("new.remove")}
                    </button>
                  )}
                </div>
                {isOpen && (
                  <div className="new-card-body">
                    <EnvironmentFields
                      project={d.name}
                      value={e}
                      others={others}
                      wrong={wrongEnvironment(e.name, restOf(d, at))}
                      database={d.database}
                      onChange={(change) =>
                        set({
                          environments: d.environments.map((x, i) =>
                            i === at ? { ...x, ...change } : change.alias ? { ...x, alias: false } : x,
                          ),
                        })
                      }
                    />
                  </div>
                )}
              </li>
            );
          })}
          <li>
            <button
              type="button"
              className="new-dashed"
              onClick={() => addEnv(newEnvironment(d.environments.map((e) => ({ name: e.name, latest: e.source === "latest" }))))}
            >
              <span aria-hidden="true">{t("new.plus")}</span> {t("new.environment.add")}
            </button>
          </li>
        </ul>
      </>
    );
  } else if (d.step === REVIEW) {
    const part = (step: number, title: TextKey, rows: [string, string][]) => (
      <section className="new-part" aria-label={t(title)}>
        <div className="new-part-head">
          <h3>{t(title)}</h3>
          <button type="button" className="new-text" onClick={() => set({ step })}>
            {t("new.change")}
          </button>
        </div>
        <dl>
          {rows.map(([k, v], n) => (
            <div key={n}>
              <dt>{k}</dt>
              <dd>{v}</dd>
            </div>
          ))}
        </dl>
      </section>
    );
    const yes = (on: boolean) => t(on ? "new.yes" : "new.no");
    body = (
      <>
        {part(0, "new.step.project", [
          [t("new.displayName"), d.displayName],
          [t("new.name"), d.name],
          [t("new.test"), yes(d.test)],
          [t("new.database"), yes(d.database)],
        ])}
        {part(1, "new.step.repository", [
          [t("new.repository.name"), `${owner}/${d.repoName}`],
          [t("new.description"), d.description || t("new.none")],
          [t("new.private"), yes(d.private)],
          [t("new.merge"), t(`new.merge.${d.merge}` as TextKey)],
          [t("new.deleteBranch"), yes(d.deleteBranch)],
          [t("new.issues"), yes(d.issues)],
          [t("new.wiki"), yes(d.wiki)],
          [t("new.projects"), yes(d.projects)],
        ])}
        {part(2, "new.step.components", d.components.map((c): [string, string] => [c.name, about(c)]))}
        {part(3, "new.step.environments", d.environments.map((e): [string, string] => [e.name, aboutEnv(e)]))}
      </>
    );
  } else {
    const plan = planned.state === "read" ? planned.plan : null;
    body = (
      <>
        {planned.state === "asking" && <p className="resource-note">{t("overview.reading")}</p>}
        {planned.state === "unread" && (
          <p className="new-refused" role="alert">
            {t("new.plan.unread")}
          </p>
        )}
        {planned.state === "refused" && (
          <p className="new-refused" role="alert">
            {t("new.failed.invalid")} {planned.detail}
          </p>
        )}
        {plan && (
          <>
            <Before plan={plan} connections={connections} />
            <p className="new-not">
              <strong>{t("new.not")}</strong> {t("new.not.about")}
            </p>
            <details className="new-file">
              <summary>{t("new.file.see")}</summary>
              <pre>{JSON.stringify(file, null, 2)}</pre>
            </details>
            {!d.private && (
              <div className="new-switches">
                <Switch name={t("new.public.yes")} on={d.publicYes} onChange={(publicYes) => set({ publicYes })} warning={t("new.private.warning.again")} />
              </div>
            )}
          </>
        )}
        {failed && (
          <p className="new-refused" role="alert">
            <WhyNot failed={failed} vendor="github" />
          </p>
        )}
      </>
    );
  }

  const last = d.step === CONFIRM;
  const ready = last ? planned.state === "read" && (d.private || d.publicYes) && !busy : filled(d, d.step) && !taken && free.state !== "asking";
  // A step is reached when every step before it is filled.
  const reach = (step: number) => STEPS.slice(0, step).every((_, n) => filled(d, n));

  return (
    <main className="resource new">
      <div className="new-title">
        <h1>{t("new.title")}</h1>
        <button type="button" className="new-text" onClick={cancel}>
          {t("new.cancel")}
        </button>
      </div>
      <nav className="new-steps" aria-label={t("new.steps")}>
        <button type="button" className="new-back" disabled={d.step === 0 || busy} onClick={() => set({ step: d.step - 1 })}>
          {t("new.back")}
        </button>
        <ol>
          {STEPS.map((name, n) => (
            <li key={name} className={n === d.step ? "new-step-now" : n < d.step ? "new-step-done" : undefined}>
              <button type="button" aria-current={n === d.step ? "step" : undefined} disabled={busy || (n > d.step && !reach(n))} onClick={() => set({ step: n })}>
                <span className="new-circle">
                  {n + 1}
                  {n < d.step && (
                    <span className="new-mark" aria-hidden="true">
                      {t("tasks.step.mark")}
                    </span>
                  )}
                </span>
                <span className="new-step-name">{t(`new.step.${name}` as TextKey)}</span>
              </button>
            </li>
          ))}
        </ol>
        <button type="button" className="new-next" disabled={!ready} onClick={() => (last ? start() : set({ step: d.step + 1 }))}>
          {t(last ? "new.create" : "new.next")}
        </button>
      </nav>
      <section className="new-body" aria-label={t(`new.step.${STEPS[d.step]}` as TextKey)}>
        <h2>{t("new.heading", { n: d.step + 1, name: t(`new.heading.${STEPS[d.step]}` as TextKey) })}</h2>
        <p className="new-about">{t(`new.about.${STEPS[d.step]}` as TextKey)}</p>
        {body}
      </section>
    </main>
  );
}
