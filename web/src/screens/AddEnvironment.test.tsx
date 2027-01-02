import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { ADD_ENVIRONMENT_KEY, AddEnvironment, AddEnvironmentBlock, addEnvironmentAsked, addEnvironmentPath } from "./AddEnvironment";
import { type Connection } from "./Connections";
import { PROJECTS_API } from "./Overview";

beforeEach(() => window.sessionStorage.clear());
afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) =>
  en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));

type Call = { url: string; method: string; body?: string };
function service(answers: Record<string, (call: Call) => { status?: number; body?: unknown }>) {
  const calls: Call[] = [];
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    const call = { url, method: init?.method ?? "GET", body: init?.body as string | undefined };
    calls.push(call);
    const { status = 200, body = {} } = (answers[`${call.method} ${url}`] ?? answers[url] ?? (() => ({ status: 404 })))(call);
    return Promise.resolve({ ok: status >= 200 && status < 300, status, json: () => Promise.resolve(body) });
  });
  return calls;
}

const github = (): Connection => ({ family: "repository", vendor: "github", status: "connected", account: "example-org", access: "read", raise: "vendor" });
const projects = (names: string[], more: Record<string, unknown> = {}) => ({
  projects: [
    {
      repository: { owner: "example-org", name: "loja", link: "https://github.example/example-org/loja" },
      file: {
        found: true,
        valid: true,
        content: {
          name: "loja",
          database: null,
          components: [{ name: "web" }],
          environments: names.map((name) => ({ name, alias: false, versions: { source: name === "dev" ? "latest" : "promoted" }, tenants: [{ name: "acme" }] })),
          ...more,
        },
      },
    },
  ],
});
const plan = {
  name: "Add the environment demo",
  before: [
    { what: "Write the environment demo in the project file", where: "GitHub · example-org/loja, a new branch" },
    { what: "Open a pull request to the main line, for you to merge", where: "GitHub · example-org/loja" },
  ],
  steps: ["a", "b", "c", "d"],
  needs: [{ vendor: "github", write: true }],
};
function add(answers: Parameters<typeof service>[0] = {}, search = "", environments = ["dev"], more: Record<string, unknown> = {}) {
  const calls = service({ [PROJECTS_API]: () => ({ body: projects(environments, more) }), "POST /api/tasks/plan": () => ({ body: plan }), ...answers });
  const leave = vi.fn();
  render(
    <I18nProvider>
      <AddEnvironment project="loja" connections={[github()]} search={search} leave={leave} />
    </I18nProvider>,
  );
  return { calls, leave };
}
const input = { owner: "example-org", name: "loja", project: "loja", environment: "demo", region: "us-central1", from: "dev", confirm: false, alias: false };
const wanted = JSON.stringify({ kind: "add environment", input });
const field = (label: string) => screen.getByLabelText(label) as HTMLInputElement;
const named = async (name: string) => fireEvent.change(await screen.findByLabelText(en["new.environment.name"]), { target: { value: name } });
const button = (name: string) => screen.getByRole("button", { name }) as HTMLButtonElement;
const toggle = (name: string) => fireEvent.click(screen.getByRole("switch", { name: new RegExp("^" + name) }));

test("the address of the screen names the project, and nothing else", () => {
  expect(addEnvironmentAsked(addEnvironmentPath("loja"))).toEqual({ project: "loja" });
  expect(addEnvironmentAsked("/console/add-environment/loja/uat")).toBeNull();
});

test("the dashed block is there while the project has an environment", () => {
  const block = (environments: number) =>
    render(
      <I18nProvider>
        <AddEnvironmentBlock project="loja" environments={environments} />
      </I18nProvider>,
    );
  block(3);
  expect(screen.getByRole("link", { name: `+ ${en["project.add"]}` }).getAttribute("href")).toBe("/console/add-environment/loja");
  cleanup();
  expect(block(0).container.textContent).toBe("");
});

test("the form is described, then the proposal shows, and Start starts the task", async () => {
  const { calls, leave } = add({ "POST /api/tasks": () => ({ status: 201, body: { id: "t-9" } }) });
  await named("demo");
  expect(field(en["new.region"]).value).toBe("us-central1");
  expect(field(en["new.versions.fromWhich"]).value).toBe("dev");
  expect(screen.getByText(en["environment.add.closed"])).toBeTruthy();
  expect(calls.some((c) => c.url === "/api/tasks/plan")).toBe(false);
  fireEvent.click(button(en["promote.next"]));
  expect(await screen.findByText("Write the environment demo in the project file")).toBeTruthy();
  expect(screen.getByRole("heading", { name: text("environment.add.title", { name: "demo" }), level: 1 })).toBeTruthy();
  expect(screen.getByText(en["environment.add.not"])).toBeTruthy();
  expect(calls.find((c) => c.url === "/api/tasks/plan")!.body).toBe(wanted);
  expect(calls.some((c) => c.url === "/api/tasks")).toBe(false);
  expect(screen.getByRole("link", { name: en["automation.cancel"] }).getAttribute("href")).toBe("/console/projects/loja");
  fireEvent.click(button(en["automation.start"]));
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t-9"));
  expect(calls.find((c) => c.url === "/api/tasks")!.body).toBe(wanted);
});

test("every property goes as it was chosen, and Back keeps what was typed", async () => {
  const { calls } = add();
  await named("demo");
  toggle(en["new.versions.confirm"]);
  toggle(en["new.alias"]);
  fireEvent.click(button(en["promote.next"]));
  await screen.findByRole("button", { name: en["automation.start"] });
  expect(JSON.parse(calls.at(-1)!.body!).input).toEqual({ ...input, confirm: true, alias: true });
  fireEvent.click(button(en["new.back"]));
  expect(field(en["new.environment.name"]).value).toBe("demo");
  fireEvent.click(screen.getByRole("radio", { name: en["new.versions.latest"] }));
  toggle(en["new.alias"]);
  fireEvent.click(button(en["promote.next"]));
  await screen.findByRole("button", { name: en["automation.start"] });
  expect(JSON.parse(calls.at(-1)!.body!).input).toEqual({ ...input, from: "" });
});

test("a name that does not serve says why and goes no further", async () => {
  add({}, "", ["dev", "uat"]);
  await named("");
  expect(screen.queryByRole("alert")).toBeNull();
  expect(button(en["promote.next"]).disabled).toBe(true);
  for (const [name, why] of [
    ["a-b", en["new.name.bad"]],
    ["a".repeat(15), text("new.name.long", { count: 15 })],
    ["prd", en["new.environment.prd"]],
    ["remove", en["new.name.never"]],
    ["uat", text("environment.add.there", { name: "uat" })],
    ["loja", en["new.environment.isProject"]],
    ["web", en["new.environment.isComponent"]],
    ["acme", en["new.environment.isTenant"]],
    ["demonstration", ""],
    ["demonstrations", text("new.environment.together", { project: "loja", count: 18, max: 17 })],
  ] as const) {
    await named(name);
    expect(screen.queryByRole("alert")?.textContent ?? "").toBe(why);
    expect(button(en["promote.next"]).disabled).toBe(why !== "");
  }
});

test("with a database the region is the one of the shared instance; without one it is free", async () => {
  add({}, "", ["dev"], { database: { provider: "gcp-cloud-sql" } });
  await named("demo");
  expect(screen.getByText(en["environment.add.closed.database"])).toBeTruthy();
  fireEvent.change(field(en["new.region"]), { target: { value: "southamerica-east1" } });
  expect(screen.getByRole("alert").textContent).toBe(text("new.region.shared", { region: "us-central1" }));
  expect(button(en["promote.next"]).disabled).toBe(true);
  cleanup();
  add();
  await named("demo");
  fireEvent.change(field(en["new.region"]), { target: { value: "southamerica-east1" } });
  expect(button(en["promote.next"]).disabled).toBe(false);
});

test("the clean alias another environment has is not taken from it here", async () => {
  add({}, "", [], { environments: [{ name: "dev", alias: true, versions: { source: "latest" }, tenants: [] }] });
  await named("demo");
  toggle(en["new.alias"]);
  expect(screen.getByText(text("new.alias.taken", { name: "dev" }))).toBeTruthy();
  expect(button(en["promote.next"]).disabled).toBe(true);
});

test("without the access to write, Start raises it and the task starts on the way back", async () => {
  const first = add({ "POST /api/tasks": () => ({ status: 409, body: { error: "needs write" } }) });
  await named("demo");
  fireEvent.click(button(en["promote.next"]));
  fireEvent.click(await screen.findByRole("button", { name: en["automation.start"] }));
  await waitFor(() => expect(first.leave).toHaveBeenCalledWith(`/api/connections/github/raise?for=task&back=${encodeURIComponent("/console/add-environment/loja")}`));
  expect(window.sessionStorage.getItem(ADD_ENVIRONMENT_KEY)).toContain("demo");
  cleanup();
  const kept = window.sessionStorage.getItem(ADD_ENVIRONMENT_KEY)!;
  const back = add({ "POST /api/tasks": () => ({ status: 201, body: { id: "t-10" } }) }, "?github=raised");
  await waitFor(() => expect(back.leave).toHaveBeenCalledWith("/console/tasks/t-10"));
  expect(window.sessionStorage.getItem(ADD_ENVIRONMENT_KEY)).toBeNull();
  cleanup();
  // Given up at the vendor: what was described still shows.
  window.sessionStorage.setItem(ADD_ENVIRONMENT_KEY, kept);
  add({}, "?github=cancelled");
  expect(await screen.findByRole("heading", { name: text("environment.add.title", { name: "demo" }), level: 1 })).toBeTruthy();
  expect(screen.getByRole("alert").textContent).toContain(text("starting.failed.cancelled", { vendor: en["connections.vendor.github"] }));
});

test("a project with no environment left takes no more", async () => {
  add({}, "", []);
  expect(await screen.findByText(en["environment.add.leaving"])).toBeTruthy();
  expect(screen.queryByLabelText(en["new.environment.name"])).toBeNull();
});

test("when another task holds the project the screen names it and leads to it", async () => {
  add({ "POST /api/tasks": () => ({ status: 409, body: { error: "held", task: { id: "t-1", name: "Initialize", state: "stopped", project: "loja", environment: "dev" } } }) });
  await named("demo");
  fireEvent.click(button(en["promote.next"]));
  fireEvent.click(await screen.findByRole("button", { name: en["automation.start"] }));
  expect((await screen.findByRole("alert")).textContent).toContain(text("starting.failed.held.stopped", { what: "dev · loja" }));
  expect(screen.getByRole("link", { name: text("starting.failed.held.open", { name: "Initialize" }) }).getAttribute("href")).toBe("/console/tasks/t-1");
});
