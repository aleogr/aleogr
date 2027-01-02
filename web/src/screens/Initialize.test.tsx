import { afterEach, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { type Connection } from "./Connections";
import { INITIALIZE_READY_API, Initialize, initializeAsked, initializePath } from "./Initialize";
import { CLOUD_API, PROJECTS_API } from "./Overview";

afterEach(() => {
  vi.unstubAllGlobals();
  window.sessionStorage.clear();
});

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) =>
  en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));

const connections = [
  { vendor: "github", status: "connected", access: "read" },
  { vendor: "gcp", status: "connected", access: "read" },
] as Connection[];
const file = {
  version: 1,
  name: "loja",
  displayName: "Loja do Bairro",
  components: [
    { name: "web", kind: "service", address: "main", database: "project" },
    { name: "cleanup", kind: "job", schedule: "0 3 * * *", database: "project" },
    { name: "report", kind: "job", schedule: null },
    { name: "api", kind: "service", address: "path" },
    { name: "worker", kind: "service", address: "none" },
    { name: "help", kind: "static", address: "path" },
  ],
  environments: [
    { name: "dev", region: "us-central1", database: { instance: "shared" } },
    { name: "uat", region: "us-central1", access: "closed", address: { kind: "aleogr" }, database: { instance: "own" }, tenants: [{ name: "bistro" }, { name: "acme" }] },
  ],
};
const projects = { projects: [{ repository: { name: "loja-repo", owner: "example-org", link: "" }, file: { found: true, valid: true, content: file } }] };
// uat is in the cloud; dev is not.
const cloud = { projects: [{ name: "loja", environments: [{ name: "uat", box: { id: "aleogr-uat-loja-b5e3" } }] }] };
const planned = {
  name: "Initialize dev",
  before: [
    { what: "Folder loja: holds the boxes of this project", where: "Google Cloud" },
    { what: "Box aleogr-dev-loja-a4d2: holds everything of this environment", where: "Google Cloud" },
    { what: "Service loja-api: closed", where: "Google Cloud · us-central1" },
  ],
  cost: "No cost",
  costNote: "A folder, a box and an identity cost nothing.",
  steps: ["one", "two", "three"],
  needs: [
    { vendor: "github", write: false },
    { vendor: "gcp", write: true },
  ],
};
const ready = `${INITIALIZE_READY_API}?project=loja&environment=dev`;
const readyUat = `${INITIALIZE_READY_API}?project=loja&environment=uat`;

type Call = { url: string; method: string; body?: string };
type Answers = Record<string, (call: Call) => { status?: number; body?: unknown }>;
function service(answers: Answers) {
  const calls: Call[] = [];
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    const call = { url, method: init?.method ?? "GET", body: init?.body as string | undefined };
    calls.push(call);
    const { status = 200, body = {} } = (answers[`${call.method} ${url}`] ?? answers[url] ?? (() => ({ status: 404 })))(call);
    return Promise.resolve({ ok: status >= 200 && status < 300, status, json: () => Promise.resolve(body) });
  });
  return calls;
}
const everything: Answers = {
  [PROJECTS_API]: () => ({ body: projects }),
  [CLOUD_API]: () => ({ body: cloud }),
  [ready]: () => ({ body: { folder: "yes", schedules: 1 } }),
  [readyUat]: () => ({ body: { folder: "yes", schedules: 1 } }),
  "POST /api/tasks/plan": () => ({ body: planned }),
};
function open(more: Answers = {}, environment = "dev", search = "") {
  const calls = service({ ...everything, ...more });
  const leave = vi.fn();
  render(
    <I18nProvider>
      <Initialize project="loja" environment={environment} connections={connections} search={search} suffix="a4d2" leave={leave} />
    </I18nProvider>,
  );
  return { calls, leave };
}
const start = () => screen.getByRole("button", { name: en["automation.start"] }) as HTMLButtonElement;
// What the file says of dev, as the task takes it: the services, the static
// sites and the jobs, each sorted.
const wanted = JSON.stringify({
  kind: "initialize environment",
  input: { owner: "example-org", name: "loja-repo", project: "loja", environment: "dev", region: "us-central1", suffix: "a4d2", services: ["api", "web", "worker"], sites: ["help"], jobs: ["cleanup", "report"], schedules: { cleanup: "0 3 * * *" }, elsewhere: 1, database: ["cleanup", "web"] },
});

test("the page is asked for under the environment", () => {
  expect(initializePath("loja", "dev")).toBe("/console/projects/loja/dev/initialize");
  expect(initializeAsked("/console/projects/loja/dev/initialize")).toEqual({ project: "loja", environment: "dev" });
  expect(initializeAsked("/console/projects/loja/dev")).toBeNull();
});

test("initializing shows each thing, that it costs nothing, and starts with one button", async () => {
  const { calls, leave } = open({ "POST /api/tasks": () => ({ status: 201, body: { id: "t-1" } }) });
  expect(await screen.findByText("Service loja-api: closed")).toBeTruthy();
  expect(screen.getByRole("heading", { name: text("initialize.title", { environment: "dev" }), level: 1 })).toBeTruthy();
  expect(screen.getByText("Loja do Bairro · Google Cloud · us-central1")).toBeTruthy();
  expect(screen.getByText("No cost")).toBeTruthy();
  expect(screen.getByText(planned.costNote)).toBeTruthy();
  expect(screen.getByText(en["initialize.not"])).toBeTruthy();
  expect(calls.find((c) => c.url === "/api/tasks/plan")!.body).toBe(wanted);
  // Nothing costs, so no switch stands before Start.
  expect(screen.queryByRole("switch")).toBeNull();
  expect(start().disabled).toBe(false);
  expect(calls.some((c) => c.url === "/api/tasks")).toBe(false);
  fireEvent.click(start());
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t-1"));
  expect(calls.find((c) => c.url === "/api/tasks")!.body).toBe(wanted);
  expect(screen.getByRole("link", { name: en["automation.cancel"] }).getAttribute("href")).toBe("/console/projects/loja/dev");
});

test("a schedule that is charged asks that the cost be seen before Start", async () => {
  const charged = {
    ...planned,
    before: [...planned.before, { what: "Schedule loja-cleanup: starts the job by itself at 0 3 * * *, in UTC", where: "Google Cloud · us-central1", cost: "US$0.10 a month" }],
    cost: "US$0.10 a month",
  };
  open({ "POST /api/tasks/plan": () => ({ body: charged }) });
  expect((await screen.findAllByText("US$0.10 a month")).length).toBeGreaterThan(0);
  expect(screen.getByText(en["initialize.seen"])).toBeTruthy();
  const seen = screen.getByRole("switch");
  expect(start().disabled).toBe(true);
  fireEvent.click(seen);
  expect(start().disabled).toBe(false);
});

test("when the schedules could not be counted the plan is asked without the count", async () => {
  const { calls } = open({ [ready]: () => ({ body: { folder: "yes" } }) });
  expect(await screen.findByText("Service loja-api: closed")).toBeTruthy();
  const input = JSON.parse(calls.find((c) => c.url === "/api/tasks/plan")!.body ?? "{}").input;
  expect(input.schedules).toEqual({ cleanup: "0 3 * * *" });
  expect("elsewhere" in input).toBe(false);
});

test("without the role to create a folder the page says what is missing and Start stays off", async () => {
  open({ [ready]: () => ({ body: { folder: "no" } }) });
  expect(await screen.findByText(en["initialize.role.about"])).toBeTruthy();
  expect(screen.getByRole("link", { name: en["platform.create.role.how"] }).getAttribute("href")).toMatch(/^https:\/\/cloud\.google\.com\//);
  expect(await screen.findByText("Service loja-api: closed")).toBeTruthy();
  expect(start().disabled).toBe(true);
});

test("an environment already in the cloud is completed in the same box", async () => {
  const { calls } = open({}, "uat");
  expect(await screen.findByText(text("initialize.again", { box: "aleogr-uat-loja-b5e3" }))).toBeTruthy();
  expect(await screen.findByText("Service loja-api: closed")).toBeTruthy();
  // The box that is there, not a new one.
  const asked = calls.find((c) => c.url === "/api/tasks/plan");
  expect(JSON.parse(asked?.body ?? "{}").input.suffix).toBe("b5e3");
  // Closed and under the console's domain: the address goes with it, with
  // the services and the static site it leads to, and never a job.
  expect(JSON.parse(asked?.body ?? "{}").input.door).toEqual({ web: "main", api: "path", help: "path" });
  // And the ones of its tenants.
  expect(JSON.parse(asked?.body ?? "{}").input.tenants).toEqual(["acme", "bistro"]);
  // Its database is an instance of its own: none is asked for here, and
  // the page says so.
  expect("database" in JSON.parse(asked?.body ?? "{}").input).toBe(false);
  expect(screen.getByText(en["initialize.not.own"])).toBeTruthy();
  expect(start().disabled).toBe(false);
});

test("the environment of a launch sends its ceiling, and its address is not made here", async () => {
  const open_ = { ...file.environments[0], name: "prd", access: "open", instances: 2, address: { kind: "own", domain: "loja.com.br" }, database: null, versions: { source: "promoted", from: "dev", confirm: true } };
  const launched = { ...file, environments: [...file.environments, open_] };
  const { calls } = open({ [PROJECTS_API]: () => ({ body: { projects: [{ ...projects.projects[0], file: { found: true, valid: true, content: launched } }] } }) }, "prd");
  await screen.findByText("Service loja-api: closed");
  const sent = JSON.parse(calls.find((c) => c.url === "/api/tasks/plan")?.body ?? "{}").input;
  expect(sent.instances).toBe(2);
  expect("door" in sent).toBe(false);
  expect(screen.getByText(text("initialize.not.launch", { domain: "loja.com.br" }))).toBeTruthy();
});

test("the environment of a launch that needs a database of its own is not started", async () => {
  const open_ = { ...file.environments[0], name: "prd", access: "open", instances: 1, address: { kind: "own", domain: "loja.com.br" }, database: { instance: "own" }, versions: { source: "promoted", from: "dev", confirm: true } };
  const launched = { ...file, environments: [...file.environments, open_] };
  const { calls } = open({ [PROJECTS_API]: () => ({ body: { projects: [{ ...projects.projects[0], file: { found: true, valid: true, content: launched } }] } }) }, "prd");
  expect(await screen.findByText(en["launch.noDatabase"])).toBeTruthy();
  expect(calls.some((c) => c.url === "/api/tasks/plan")).toBe(false);
});

test("an environment that receives by promotion says where from, and the page says nothing is made for the automation", async () => {
  const promoted = { ...file, environments: [file.environments[0], { ...file.environments[1], versions: { source: "promoted", from: "dev", confirm: false } }] };
  const { calls } = open(
    { [PROJECTS_API]: () => ({ body: { projects: [{ ...projects.projects[0], file: { found: true, valid: true, content: promoted } }] } }), [CLOUD_API]: () => ({ body: { projects: [] } }) },
    "uat",
  );
  expect(await screen.findByText(text("initialize.about.promoted", { from: "dev" }))).toBeTruthy();
  await screen.findByText("Service loja-api: closed");
  expect(JSON.parse(calls.find((c) => c.url === "/api/tasks/plan")?.body ?? "{}").input.from).toBe("dev");
  // The environment that takes the newest version says nothing of it.
  cleanup();
  const plain = open();
  await screen.findByText("Service loja-api: closed");
  expect("from" in JSON.parse(plain.calls.find((c) => c.url === "/api/tasks/plan")?.body ?? "{}").input).toBe(false);
});

test("a box with a name the console does not give is not completed", async () => {
  const odd = { projects: [{ name: "loja", environments: [{ name: "uat", box: { id: "some-other-box" } }] }] };
  const { calls } = open({ [CLOUD_API]: () => ({ body: odd }) }, "uat");
  expect(await screen.findByText(text("initialize.exists", { box: "some-other-box" }))).toBeTruthy();
  expect(screen.queryByRole("button", { name: en["automation.start"] })).toBeNull();
  expect(screen.getByRole("link", { name: en["initialize.back"] }).getAttribute("href")).toBe("/console/projects/loja/uat");
  expect(calls.some((c) => c.url.startsWith("/api/tasks"))).toBe(false);
});

test("an environment the project file does not have starts nothing", async () => {
  const { calls } = open({}, "prd");
  expect(await screen.findByText(en["initialize.none"])).toBeTruthy();
  expect(calls.some((c) => c.url.startsWith("/api/tasks"))).toBe(false);
});

test("without the access to write, Start raises it at Google and the same environment starts on the way back", async () => {
  const first = open({ "POST /api/tasks": () => ({ status: 409, body: { error: "needs write" } }) });
  await screen.findByText("Service loja-api: closed");
  fireEvent.click(start());
  await waitFor(() =>
    expect(first.leave).toHaveBeenCalledWith(`/api/connections/gcp/raise?for=task&back=${encodeURIComponent("/console/projects/loja/dev/initialize")}`),
  );
  cleanup();
  const leave = vi.fn();
  const calls = service({ ...everything, "POST /api/tasks": () => ({ status: 201, body: { id: "t-2" } }) });
  render(
    <I18nProvider>
      {/* Another suffix would be drawn now: what starts is what was shown. */}
      <Initialize project="loja" environment="dev" connections={connections} search="?gcp=raised" suffix="zzzz" leave={leave} />
    </I18nProvider>,
  );
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t-2"));
  expect(calls.find((c) => c.url === "/api/tasks")!.body).toBe(wanted);
});

test("an environment with no address of its own asks for no guest", async () => {
  open();
  expect(await screen.findByText("Service loja-api: closed")).toBeTruthy();
  expect(screen.queryByLabelText(en["initialize.guest"])).toBeNull();
});

test("the first guest goes beside what the task takes, and is not laid out", async () => {
  const { calls, leave } = open({ "POST /api/tasks": () => ({ status: 201, body: { id: "t-3" } }) }, "uat");
  const field = (await screen.findByLabelText(en["initialize.guest"])) as HTMLInputElement;
  expect(screen.getByText(en["initialize.guest.about"])).toBeTruthy();

  // Not an address: said, and Start stays off.
  fireEvent.change(field, { target: { value: "ana@example" } });
  expect(await screen.findByText(en["initialize.guest.wrong"])).toBeTruthy();
  expect(start().disabled).toBe(true);

  fireEvent.change(field, { target: { value: " ana@example.com " } });
  await waitFor(() => expect(screen.queryByText(en["initialize.guest.wrong"])).toBeNull());
  await waitFor(() => expect(start().disabled).toBe(false));
  // What is laid out says there is a guest, never who.
  const plans = calls.filter((c) => c.url === "/api/tasks/plan");
  expect(plans.every((c) => !c.body!.includes("ana@"))).toBe(true);
  await waitFor(() => expect(JSON.parse(calls.filter((c) => c.url === "/api/tasks/plan").at(-1)!.body!).input.guest).toBe(true));

  fireEvent.click(start());
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t-3"));
  const sent = JSON.parse(calls.find((c) => c.url === "/api/tasks")!.body!);
  expect(sent.guest).toBe("ana@example.com");
  expect(sent.input.guest).toBe(true);
  expect(JSON.stringify(sent.input)).not.toContain("ana@");
});

test("left empty, the task starts with no guest", async () => {
  const { calls, leave } = open({ "POST /api/tasks": () => ({ status: 201, body: { id: "t-4" } }) }, "uat");
  await screen.findByLabelText(en["initialize.guest"]);
  await waitFor(() => expect(start().disabled).toBe(false));
  fireEvent.click(start());
  await waitFor(() => expect(leave).toHaveBeenCalled());
  const sent = JSON.parse(calls.find((c) => c.url === "/api/tasks")!.body!);
  expect(sent.guest).toBeUndefined();
  expect(sent.input.guest).toBeUndefined();
});
