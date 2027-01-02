import { readFileSync } from "node:fs";
import { join } from "node:path";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { type Connection } from "./Connections";
import { DRAFT_KEY, NEW_PROJECT_PATH, NewProject, PROJECTS_CHECK_API, TASKS_PLAN_API, compose, emptyDraft, shortFrom, type Draft } from "./NewProject";

beforeEach(() => window.sessionStorage.clear());
afterEach(() => vi.unstubAllGlobals());

const github = (more: Partial<Connection> = {}): Connection => ({ family: "repository", vendor: "github", status: "connected", account: "operator", access: "read", raise: "vendor", ...more });
const others: Connection[] = [
  { family: "cloud", vendor: "gcp", status: "connected", access: "read" },
  { family: "dns", vendor: "cloudflare", status: "connected", access: "read" },
];

// Two drafts as the wizard holds them: the smallest one, and one with
// every kind of component, a database and two environments. The files they
// become are kept in testdata, where the service's tests check them
// against the schema (api/internal/project).
export const small: Draft = { ...emptyDraft(), displayName: "Padaria da Esquina", name: "padaria", repoName: "padaria", description: "Bread every morning" };
export const full: Draft = {
  ...small,
  test: true,
  database: true,
  private: false,
  merge: "rebase",
  wiki: true,
  components: [
    { name: "web", kind: "service", path: "web", version: "1.24", address: "main", public: true, database: true, schedule: "" },
    { name: "worker", kind: "service", path: "services/worker", version: "1.24", address: "none", public: false, database: false, schedule: "" },
    { name: "cleanup", kind: "job", path: "cleanup", version: "1.24", address: "path", public: false, database: true, schedule: "0 3 * * *" },
    { name: "report", kind: "job", path: "report", version: "1.24", address: "path", public: false, database: false, schedule: " " },
    { name: "help", kind: "static", path: "help", version: "", address: "none", public: false, database: true, schedule: "" },
  ],
  environments: [
    { name: "dev", region: "us-central1", source: "latest", from: "", confirm: false, alias: false },
    { name: "uat", region: "southamerica-east1", source: "promoted", from: "dev", confirm: true, alias: true },
  ],
};
const fixture = (name: string) => JSON.parse(readFileSync(join(__dirname, "testdata", name), "utf8")) as unknown;

test("a short name comes from the name as people write it", () => {
  expect(shortFrom("Padaria da Esquina")).toBe("padariadaesqui");
  expect(shortFrom("Açaí 2000")).toBe("acai2000");
  expect(shortFrom("123 Go!")).toBe("go");
});

test("the file the wizard composes is the one the service's tests check against the schema", () => {
  expect(compose(small, "operator")).toEqual(fixture("new-project-small.json"));
  expect(compose(full, "operator")).toEqual(fixture("new-project-full.json"));
});

type Call = { url: string; method: string; body?: string };
function service(answers: Record<string, (call: Call) => { status?: number; body?: unknown }>) {
  const calls: Call[] = [];
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    const call = { url, method: init?.method ?? "GET", body: init?.body as string | undefined };
    calls.push(call);
    const key = call.method === "GET" ? url.split("?")[0] : `${call.method} ${url}`;
    const { status = 200, body = {} } = (answers[key] ?? (() => ({ status: 404 })))(call);
    return Promise.resolve({ ok: status >= 200 && status < 300, status, json: () => Promise.resolve(body) });
  });
  return calls;
}
const plan = {
  name: "New project",
  before: [
    { what: "Create the repository, private and with nothing in it", where: "GitHub · operator/padaria" },
    { what: "Write the project file, .aleogr/project.json", where: "GitHub · operator/padaria, main line" },
  ],
  steps: ["a", "b", "c", "d"],
  needs: [{ vendor: "github", write: true }],
};
const free = () => ({ body: { name: { free: true }, repository: { free: true } } });

function open(props: Partial<Parameters<typeof NewProject>[0]> = {}) {
  const leave = vi.fn();
  render(
    <I18nProvider>
      <NewProject connections={[github(), ...others]} wait={0} leave={leave} {...props} />
    </I18nProvider>,
  );
  return leave;
}
const next = () => screen.getByRole("button", { name: en["new.next"] }) as HTMLButtonElement;
const field = (name: string) => screen.getByRole("textbox", { name: new RegExp("^" + name) }) as HTMLInputElement;
const stepNow = () => screen.getByRole("navigation", { name: en["new.steps"] }).querySelector("[aria-current=step]")?.textContent ?? "";

test("the wizard goes step by step, and nothing is asked to be created before Create", async () => {
  const calls = service({ [PROJECTS_CHECK_API]: free, [`POST ${TASKS_PLAN_API}`]: () => ({ body: plan }), "POST /api/tasks": () => ({ status: 201, body: { id: "t-1" } }) });
  const leave = open();
  expect(stepNow()).toContain(en["new.step.project"]);
  expect(next().disabled).toBe(true);
  fireEvent.change(field(en["new.displayName"]), { target: { value: "Padaria" } });
  // The short name follows the name until it is typed.
  expect(field(en["new.name"]).value).toBe("padaria");
  await screen.findByText(en["new.free.yes"]);
  fireEvent.click(next());

  expect(stepNow()).toContain(en["new.step.repository"]);
  expect(field(en["new.repository.name"]).value).toBe("padaria");
  expect(field(en["new.vendorOwner"]).value).toBe(`${en["connections.vendor.github"]} · operator`);
  expect(field(en["new.vendorOwner"]).readOnly).toBe(true);
  expect((screen.getByRole("switch", { name: new RegExp("^" + en["new.private"]) }) as HTMLInputElement).checked).toBe(true);
  await screen.findByText(en["new.free.yes"]);
  fireEvent.click(next());

  expect(stepNow()).toContain(en["new.step.components"]);
  expect(screen.getByRole("button", { name: /^web/ })).toBeTruthy();
  fireEvent.click(next());
  expect(stepNow()).toContain(en["new.step.environments"]);
  expect(screen.getByRole("button", { name: /^dev/ })).toBeTruthy();
  fireEvent.click(next());

  expect(stepNow()).toContain(en["new.step.review"]);
  const repository = within(screen.getByRole("region", { name: en["new.step.repository"] }));
  expect(repository.getByText("operator/padaria")).toBeTruthy();
  // "Change" leads back to the step of the part.
  fireEvent.click(repository.getByRole("button", { name: en["new.change"] }));
  expect(stepNow()).toContain(en["new.step.repository"]);
  fireEvent.click(screen.getByRole("button", { name: new RegExp(en["new.step.review"]) }));
  fireEvent.click(next());

  // Confirm: the "Before it starts" piece, as the service laid the task out.
  expect(stepNow()).toContain(en["new.step.confirm"]);
  expect(screen.getByText(en["new.about.confirm"])).toBeTruthy();
  expect(await screen.findByText(plan.before[0].what)).toBeTruthy();
  expect(screen.getByText(en["new.total"].replace("{n}", "4"))).toBeTruthy();
  expect(screen.getByText(en["new.access.raised"])).toBeTruthy();
  expect(screen.getAllByText(en["new.access.notNeeded"]).length).toBe(2);
  expect(screen.getByText(en["new.file.see"])).toBeTruthy();
  expect(calls.filter((c) => c.method === "POST" && c.url === "/api/tasks")).toEqual([]);

  fireEvent.click(screen.getByRole("button", { name: en["new.create"] }));
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t-1"));
  const sent = JSON.parse(calls.find((c) => c.method === "POST" && c.url === "/api/tasks")!.body!) as { kind: string; input: { file: { name: string; repo: { owner: string } }; public: boolean } };
  expect(sent.kind).toBe("new project");
  expect(sent.input.file.name).toBe("padaria");
  expect(sent.input.file.repo.owner).toBe("operator");
  expect(sent.input.public).toBe(false);
  // What was typed is forgotten once the task exists.
  expect(window.sessionStorage.getItem(DRAFT_KEY)).toBeNull();
});

test("a name that is taken does not go on, and says who has it", async () => {
  service({ [PROJECTS_CHECK_API]: () => ({ body: { name: { free: false, why: "It is the name of the project in operator/loja." } } }) });
  open();
  fireEvent.change(field(en["new.displayName"]), { target: { value: "Loja" } });
  expect((await screen.findByRole("alert")).textContent).toContain("operator/loja");
  expect(next().disabled).toBe(true);
});

test("a short name that is not one does not go on, and is not asked about", async () => {
  const calls = service({ [PROJECTS_CHECK_API]: free });
  open();
  fireEvent.change(field(en["new.displayName"]), { target: { value: "Padaria" } });
  fireEvent.change(field(en["new.name"]), { target: { value: "dev" } });
  await waitFor(() => expect(next().disabled).toBe(true));
  fireEvent.change(field(en["new.name"]), { target: { value: "Pa" } });
  expect(next().disabled).toBe(true);
  expect(calls.filter((c) => c.url.includes("name=dev") || c.url.includes("name=Pa"))).toEqual([]);
});

const at = (step: number, more: Partial<Draft> = {}) => window.sessionStorage.setItem(DRAFT_KEY, JSON.stringify({ ...small, step, ...more }));

test("a public repository shows its warning and asks again before creating", async () => {
  service({ [PROJECTS_CHECK_API]: free, [`POST ${TASKS_PLAN_API}`]: () => ({ body: plan }) });
  at(1);
  open();
  expect(screen.queryByText(en["new.private.warning"])).toBeNull();
  fireEvent.click(screen.getByRole("switch", { name: new RegExp("^" + en["new.private"]) }));
  expect(screen.getByText(en["new.private.warning"])).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: new RegExp(en["new.step.confirm"]) }));
  await screen.findByText(plan.before[0].what);
  const create = screen.getByRole("button", { name: en["new.create"] }) as HTMLButtonElement;
  expect(create.disabled).toBe(true);
  fireEvent.click(screen.getByRole("switch", { name: new RegExp("^" + en["new.public.yes"]) }));
  await waitFor(() => expect(create.disabled).toBe(false));
});

test("components and environments are cards, and the dashed card adds one", () => {
  service({});
  at(2);
  open();
  fireEvent.click(screen.getByRole("button", { name: new RegExp(en["new.component.add"]) }));
  fireEvent.change(field(en["new.component.name"]), { target: { value: "api" } });
  // The folder follows the name until it is typed.
  expect(field(en["new.folder"]).value).toBe("api");
  fireEvent.click(screen.getByRole("radio", { name: en["new.kind.job"] }));
  expect(screen.getByRole("textbox", { name: new RegExp("^" + en["new.schedule"]) })).toBeTruthy();
  expect(screen.queryByRole("radiogroup", { name: en["new.address"] })).toBeNull();
  fireEvent.click(next());

  fireEvent.click(screen.getByRole("button", { name: new RegExp(en["new.environment.add"]) }));
  // No template is asked about: the name is empty, and the versions come from dev.
  expect(field(en["new.environment.name"]).value).toBe("");
  expect(next().disabled).toBe(true);
  for (const [name, why] of [
    ["api", "new.environment.isComponent"],
    ["prd", "new.environment.prd"],
    ["remove", "new.name.never"],
  ] as const) {
    fireEvent.change(field(en["new.environment.name"]), { target: { value: name } });
    expect(screen.getByRole("alert").textContent).toBe(en[why]);
    expect(next().disabled).toBe(true);
  }
  fireEvent.change(field(en["new.environment.name"]), { target: { value: "demo" } });
  expect(next().disabled).toBe(false);
  expect(screen.getByRole("button", { name: new RegExp("^demo.*" + en["new.versions.from"].replace("{from}", "dev")) })).toBeTruthy();
  const kept = JSON.parse(window.sessionStorage.getItem(DRAFT_KEY)!) as Draft;
  expect(kept.components.map((c) => c.name)).toEqual(["web", "api"]);
  expect(kept.environments.map((e) => e.name)).toEqual(["dev", "demo"]);
});

test("what the service refuses in the file is said on the last step, and Create stays off", async () => {
  service({ [`POST ${TASKS_PLAN_API}`]: () => ({ status: 400, body: { error: "not valid", detail: "components[1].name: \"web\" is already the name of another component" } }) });
  at(5);
  open();
  expect((await screen.findByRole("alert")).textContent).toContain("already the name of another component");
  expect((screen.getByRole("button", { name: en["new.create"] }) as HTMLButtonElement).disabled).toBe(true);
});

test("without the access to write, Create raises it for the task and the task starts on the way back", async () => {
  let raised = false;
  const calls = service({
    [`POST ${TASKS_PLAN_API}`]: () => ({ body: plan }),
    "POST /api/tasks": () => (raised ? { status: 201, body: { id: "t-2" } } : { status: 409, body: { error: "needs write" } }),
  });
  at(5);
  const leave = open();
  await screen.findByText(plan.before[0].what);
  fireEvent.click(screen.getByRole("button", { name: en["new.create"] }));
  await waitFor(() => expect(leave).toHaveBeenCalledWith(`/api/connections/github/raise?for=task&back=${encodeURIComponent(NEW_PROJECT_PATH)}`));
  expect((JSON.parse(window.sessionStorage.getItem(DRAFT_KEY)!) as Draft).starting).toBe(true);

  // The vendor sends the browser back: the wizard opens again and starts.
  document.body.innerHTML = "";
  raised = true;
  const back = open({ search: "?github=raised" });
  await waitFor(() => expect(back).toHaveBeenCalledWith("/console/tasks/t-2"));
  expect(calls.filter((c) => c.method === "POST" && c.url === "/api/tasks").length).toBe(2);
});

test("saying no at the vendor starts nothing, and the wizard says so", async () => {
  const calls = service({ [`POST ${TASKS_PLAN_API}`]: () => ({ body: plan }) });
  at(5, { starting: true });
  const leave = open({ search: "?github=cancelled" });
  expect(await screen.findByText(en["new.failed.cancelled"])).toBeTruthy();
  expect(calls.filter((c) => c.url === "/api/tasks")).toEqual([]);
  expect(leave).not.toHaveBeenCalled();
});

test("without the GitHub connection the wizard says so and leads to Connections", () => {
  service({});
  open({ connections: [github({ status: "not connected", account: undefined }), ...others] });
  expect(screen.getByRole("alert").textContent).toContain(en["new.needsGitHub"]);
  expect(screen.queryByRole("navigation", { name: en["new.steps"] })).toBeNull();
});

test("Cancel forgets what was typed and goes back to the Overview", () => {
  service({});
  at(3);
  const leave = open();
  fireEvent.click(screen.getByRole("button", { name: en["new.cancel"] }));
  expect(leave).toHaveBeenCalledWith("/console");
  expect(window.sessionStorage.getItem(DRAFT_KEY)).toBeNull();
});

test("a short name that is too long says so, and does not go on", () => {
  service({});
  open();
  fireEvent.change(field(en["new.displayName"]), { target: { value: "Padaria" } });
  fireEvent.change(field(en["new.name"]), { target: { value: "padariadobairro" } });
  expect(screen.getByRole("alert").textContent).toBe(en["new.name.long"].replace("{count}", "15"));
  expect(next().disabled).toBe(true);
});

test("opening the wizard again starts it empty; reading the page again keeps what was typed", () => {
  service({});
  at(0);
  open({ resumed: false });
  expect(field(en["new.displayName"]).value).toBe("");
  expect(window.sessionStorage.getItem(DRAFT_KEY)).not.toContain(small.displayName);
  cleanup();
  at(0);
  open({ resumed: true });
  expect(field(en["new.displayName"]).value).toBe(small.displayName);
});

test("each way to merge explains itself", () => {
  service({});
  at(1);
  open();
  for (const way of ["squash", "mergeCommit", "rebase"] as const) {
    const option = screen.getByRole("radio", { name: en[`new.merge.${way}`] });
    expect(option.getAttribute("aria-description")).toBe(en[`new.merge.${way}.tip`]);
    expect(option.parentElement?.querySelector("[role=tooltip]")?.textContent).toBe(en[`new.merge.${way}.tip`]);
  }
});

test("when another task works on a project of this name the wizard leads to it", async () => {
  service({ [`POST ${TASKS_PLAN_API}`]: () => ({ body: plan }), "POST /api/tasks": () => ({ status: 409, body: { error: "held", task: { id: "t-1", name: "Create the project", state: "running", project: "loja" } } }) });
  at(5);
  open();
  await screen.findByText(plan.before[0].what);
  fireEvent.click(screen.getByRole("button", { name: en["new.create"] }));
  expect((await screen.findByRole("alert")).textContent).toContain(en["starting.failed.held"].replace("{what}", "loja"));
  expect(screen.getByRole("link", { name: en["starting.failed.held.open"].replace("{name}", "Create the project") }).getAttribute("href")).toBe("/console/tasks/t-1");
});
