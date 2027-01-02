import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { ADD_ENVIRONMENT_KEY, AddEnvironment, AddEnvironmentBlock, addEnvironmentAsked, addEnvironmentPath, templatesLeft } from "./AddEnvironment";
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
const projects = (environments: string[]) => ({
  projects: [
    {
      repository: { owner: "example-org", name: "loja", link: "https://github.example/example-org/loja" },
      file: { found: true, valid: true, content: { name: "loja", environments: environments.map((name) => ({ name, versions: { source: name === "uat" ? "promoted" : "latest" } })) } },
    },
  ],
});
const plan = {
  name: "Add the environment uat",
  before: [
    { what: "Write the environment uat in the project file", where: "GitHub · example-org/loja, a new branch" },
    { what: "Open a pull request to the main line, for you to merge", where: "GitHub · example-org/loja" },
  ],
  steps: ["a", "b", "c", "d"],
  needs: [{ vendor: "github", write: true }],
};
function add(answers: Parameters<typeof service>[0], search = "", environments = ["dev"], template: "dev" | "uat" | null = "uat") {
  const calls = service({ [PROJECTS_API]: () => ({ body: projects(environments) }), "POST /api/tasks/plan": () => ({ body: plan }), ...answers });
  const leave = vi.fn();
  render(
    <I18nProvider>
      <AddEnvironment project="loja" template={template ?? undefined} connections={[github()]} search={search} leave={leave} />
    </I18nProvider>,
  );
  return { calls, leave };
}
const wanted = JSON.stringify({ kind: "add environment", input: { owner: "example-org", name: "loja", project: "loja", template: "uat" } });

test("the address of the screen names the project and a template, and no other", () => {
  expect(addEnvironmentAsked(addEnvironmentPath("loja", "uat"))).toEqual({ project: "loja", template: "uat" });
  expect(addEnvironmentAsked("/console/add-environment/loja/prd")).toBeNull();
  expect(addEnvironmentAsked("/console/add-environment/loja")).toEqual({ project: "loja" });
  expect(addEnvironmentPath("loja")).toBe("/console/add-environment/loja");
});

test("a project is offered the templates it does not have; uat only beside an environment that takes the newest version", () => {
  expect(templatesLeft([{ name: "dev", latest: true }])).toEqual(["uat"]);
  expect(templatesLeft([{ name: "stage", latest: false }])).toEqual(["dev"]);
  expect(templatesLeft([{ name: "dev", latest: true }, { name: "uat", latest: false }])).toEqual([]);
  // None left: the project is on its way out.
  expect(templatesLeft([])).toEqual([]);
  render(
    <I18nProvider>
      <AddEnvironmentBlock project="loja" left={["uat"]} />
    </I18nProvider>,
  );
  expect(screen.getByRole("link", { name: `+ ${en["project.add"]}` }).getAttribute("href")).toBe("/console/add-environment/loja");
  cleanup();
  const { container } = render(
    <I18nProvider>
      <AddEnvironmentBlock project="loja" left={[]} />
    </I18nProvider>,
  );
  expect(container.textContent).toBe("");
});

test("before it starts the screen shows what will be written and the access, and Start starts the task", async () => {
  const { calls, leave } = add({ "POST /api/tasks": () => ({ status: 201, body: { id: "t-9" } }) });
  expect(await screen.findByText("Write the environment uat in the project file")).toBeTruthy();
  expect(screen.getByRole("heading", { name: text("environment.add.title", { name: "uat" }), level: 1 })).toBeTruthy();
  expect(screen.getByText(en["environment.add.not"])).toBeTruthy();
  expect(calls.find((c) => c.url === "/api/tasks/plan")!.body).toBe(wanted);
  expect(calls.some((c) => c.url === "/api/tasks")).toBe(false);
  expect(screen.getByRole("link", { name: en["automation.cancel"] }).getAttribute("href")).toBe("/console/projects/loja");
  fireEvent.click(screen.getByRole("button", { name: en["automation.start"] }));
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t-9"));
  expect(calls.find((c) => c.url === "/api/tasks")!.body).toBe(wanted);
});

test("without the access to write, Start raises it and the task starts on the way back", async () => {
  const first = add({ "POST /api/tasks": () => ({ status: 409, body: { error: "needs write" } }) });
  fireEvent.click(await screen.findByRole("button", { name: en["automation.start"] }));
  await waitFor(() =>
    expect(first.leave).toHaveBeenCalledWith(`/api/connections/github/raise?for=task&back=${encodeURIComponent("/console/add-environment/loja/uat")}`),
  );
  expect(JSON.parse(window.sessionStorage.getItem(ADD_ENVIRONMENT_KEY)!)).toEqual({ project: "loja", sent: wanted });
  cleanup();
  const back = add({ "POST /api/tasks": () => ({ status: 201, body: { id: "t-10" } }) }, "?github=raised");
  await waitFor(() => expect(back.leave).toHaveBeenCalledWith("/console/tasks/t-10"));
  expect(window.sessionStorage.getItem(ADD_ENVIRONMENT_KEY)).toBeNull();
});

test("an environment the project already has is not proposed again", async () => {
  const { calls } = add({}, "", ["dev", "uat"]);
  expect(await screen.findByText(text("environment.add.there", { name: "uat" }))).toBeTruthy();
  expect(screen.queryByRole("button", { name: en["automation.start"] })).toBeNull();
  expect(calls.some((c) => c.url === "/api/tasks/plan")).toBe(false);
});

test("with no template in the address, the only one left is the one proposed", async () => {
  const { calls } = add({}, "", ["dev"], null);
  expect(await screen.findByText("Write the environment uat in the project file")).toBeTruthy();
  expect(screen.getByRole("heading", { name: text("environment.add.title", { name: "uat" }), level: 1 })).toBeTruthy();
  expect(calls.find((c) => c.url === "/api/tasks/plan")!.body).toBe(wanted);
});

test("with more than one template left the screen asks which, and with none it says so", async () => {
  const first = add({}, "", ["stage"], null);
  expect((await screen.findByRole("link", { name: "dev" })).getAttribute("href")).toBe("/console/add-environment/loja/dev");
  expect(first.calls.some((c) => c.url === "/api/tasks/plan")).toBe(false);
  cleanup();
  add({}, "", ["dev", "uat"], null);
  expect(await screen.findByText(en["environment.add.none"])).toBeTruthy();
});

test("when another task holds the project the screen names it and leads to it", async () => {
  add({ "POST /api/tasks": () => ({ status: 409, body: { error: "held", task: { id: "t-1", name: "Initialize", state: "stopped", project: "loja", environment: "dev" } } }) });
  fireEvent.click(await screen.findByRole("button", { name: en["automation.start"] }));
  expect((await screen.findByRole("alert")).textContent).toContain(text("starting.failed.held.stopped", { what: "dev · loja" }));
  expect(screen.getByRole("link", { name: text("starting.failed.held.open", { name: "Initialize" }) }).getAttribute("href")).toBe("/console/tasks/t-1");
});
