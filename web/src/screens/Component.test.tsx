import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { AddComponent, addComponentAsked, addComponentPath, wrongComponent } from "./AddComponent";
import { ChangeComponent, changeComponentAsked, changeComponentPath } from "./ChangeComponent";
import type { Connection } from "./Connections";
import { CLOUD_API, DOORS_API, PROJECTS_API } from "./Overview";
import { Project } from "./Project";
import { TASKS_API, TASKS_PLAN_API } from "./starting";

beforeEach(() => window.sessionStorage.clear());
afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) => en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));
const web = { name: "web", kind: "service", stack: "go", version: "1.25", path: "web", address: "main", database: "project", public: false };
const cleanup_ = { name: "cleanup", kind: "job", stack: "go", version: "1.25", path: "cleanup", schedule: "0 3 * * *", database: "project" };
const help = { name: "help", kind: "static", path: "help", address: "path", public: false };
const connections = [{ vendor: "github", status: "connected", access: "read" }] as Connection[];
const plan = { name: "x", before: [{ what: "Write it", where: "GitHub" }], cost: "No cost", steps: ["a"], needs: [{ vendor: "github", write: true }] };
function service(components: unknown[] = [web, cleanup_, help], start: { status: number; body: unknown } = { status: 201, body: { id: "t1" } }, database: unknown = { provider: "gcp-cloud-sql" }) {
  const sent: { url: string; body: string }[] = [];
  const environments = [{ name: "uat", versions: { source: "latest" }, tenants: [{ name: "acme" }] }];
  const answers: Record<string, { status: number; body: unknown }> = {
    [PROJECTS_API]: {
      status: 200,
      body: { projects: [{ repository: { owner: "example-org", name: "loja-repo", link: "https://github.example/loja" }, file: { found: true, valid: true, content: { name: "loja", displayName: "Loja", database, components, environments } } }] },
    },
    [CLOUD_API]: { status: 200, body: { projects: [] } },
    [DOORS_API]: { status: 200, body: { doors: [] } },
    [TASKS_PLAN_API]: { status: 200, body: plan },
    [TASKS_API]: start,
  };
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    if (init?.method === "POST") sent.push({ url, body: String(init.body) });
    const a = answers[url] ?? { status: 500, body: {} };
    return Promise.resolve(new Response(JSON.stringify(a.body), { status: a.status }));
  });
  return sent;
}
const shown = (what: React.ReactNode) => render(<I18nProvider>{what}</I18nProvider>);
function add(search = "") {
  const leave = vi.fn();
  shown(<AddComponent project="loja" connections={connections} search={search} leave={leave} wait={0} />);
  return leave;
}
function change(component: string, search = "") {
  const leave = vi.fn();
  shown(<ChangeComponent project="loja" component={component} connections={connections} search={search} leave={leave} wait={0} />);
  return leave;
}
const type = async (label: string, value: string) => fireEvent.change(await screen.findByLabelText(label), { target: { value } });
const pick = async (name: string) => fireEvent.click(await screen.findByRole("radio", { name }));
const start = async () => {
  const button = (await screen.findByRole("button", { name: en["automation.start"] })) as HTMLButtonElement;
  await waitFor(() => expect(button.disabled).toBe(false));
  return button;
};
const noStart = () => expect(screen.queryByRole("button", { name: en["automation.start"] })).toBeNull();
const rows = () =>
  within(screen.getByRole("region", { name: en["change.what"] }))
    .getAllByRole("row")
    .slice(1)
    .map((r) => within(r).getAllByRole("cell").map((c) => c.textContent));
const at = { owner: "example-org", name: "loja-repo", project: "loja" };

test("the addresses name the project and the component", () => {
  expect(addComponentAsked(addComponentPath("loja"))).toEqual({ project: "loja" });
  expect(addComponentAsked("/console/add-component/loja/web")).toBeNull();
  expect(changeComponentAsked(changeComponentPath("loja", "web"))).toEqual({ project: "loja", component: "web" });
  expect(changeComponentAsked("/console/projects/loja/web/change")).toBeNull();
});

test("a job is added with what was typed, and its folder follows its name", async () => {
  const sent = service();
  const leave = add();
  await type(en["new.component.name"], "reports");
  await pick(en["new.kind.job"]);
  expect((screen.getByLabelText(en["new.folder"]) as HTMLInputElement).value).toBe("reports");
  // The version of Go is the one the project uses.
  expect((screen.getByLabelText(en["new.language"]) as HTMLInputElement).value).toBe("1.25");
  await type(en["new.schedule"], "0 5 * * *");
  await start();
  expect(await screen.findByText(text("component.add.not", { folder: "reports" }))).toBeTruthy();
  await waitFor(() => expect(sent.at(-1)!.body).toContain("0 5 * * *"));
  fireEvent.click(await start());
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  const component = { name: "reports", kind: "job", path: "reports", version: "1.25", address: "", public: false, database: true, schedule: "0 5 * * *" };
  expect(sent.at(-1)).toEqual({ url: TASKS_API, body: JSON.stringify({ kind: "add component", input: { ...at, component } }) });
});

test("a static site carries nothing of a program", async () => {
  const sent = service();
  add();
  await type(en["new.component.name"], "docs");
  await pick(en["new.kind.static"]);
  await start();
  await waitFor(() => expect(JSON.parse(sent.at(-1)!.body).input.component).toEqual({ name: "docs", kind: "static", path: "docs", version: "", address: "path", public: false, database: false, schedule: "" }));
});

test("a name, an address or a folder that is taken does not start", async () => {
  const rest = { components: ["web"], environments: ["uat"], tenants: ["acme"] };
  for (const [name, key] of [["web", "component.there"], ["uat", "component.isEnvironment"], ["acme", "component.isTenant"], ["dev", "new.name.never"], ["a-b", "new.name.bad"], ["abcdefghijklmno", "new.name.long"]])
    expect(wrongComponent(name, rest)?.key).toBe(key);
  expect(wrongComponent("reports", rest)).toBeNull();
  service();
  add();
  expect(await screen.findByText(en["component.add.missing"])).toBeTruthy();
  await type(en["new.component.name"], "acme");
  expect(screen.getByText(en["component.isTenant"])).toBeTruthy();
  noStart();
  await type(en["new.component.name"], "shop");
  await start();
  await pick("main");
  expect(screen.getByText(text("component.main.taken", { name: "web" }))).toBeTruthy();
  noStart();
  await pick("path");
  await type(en["new.folder"], "web/shop");
  expect(screen.getByText(text("component.folder.taken", { name: "web" }))).toBeTruthy();
  noStart();
});

test("without a database in the project, none is offered", async () => {
  const sent = service([{ ...web, database: "none" }], undefined, null);
  add();
  await type(en["new.component.name"], "shop");
  await start();
  expect(screen.queryByRole("switch", { name: new RegExp(en["new.component.database"]) })).toBeNull();
  await waitFor(() => expect(JSON.parse(sent.at(-1)!.body).input.component.database).toBe(false));
});

test("a component changes, and its name, kind and folder are text", async () => {
  const sent = service();
  const leave = change("cleanup");
  expect(await screen.findByText(en["change.nothing"])).toBeTruthy();
  expect(screen.getAllByRole("textbox").map((x) => (x as HTMLInputElement).value)).toEqual(["1.25", "0 3 * * *"]);
  expect(screen.getByText(en["component.fixed"])).toBeTruthy();
  noStart();
  await type(en["new.schedule"], "");
  fireEvent.click(screen.getByRole("switch", { name: new RegExp("^" + en["new.component.database"]) }));
  expect(rows()).toEqual([
    [en["new.schedule"], "0 3 * * *", en["new.schedule.none"]],
    [en["new.component.database"], "Yes", "No"],
  ]);
  fireEvent.click(await start());
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  const was = { version: "1.25", address: "", public: false, database: true, schedule: "0 3 * * *" };
  expect(sent.at(-1)).toEqual({ url: TASKS_API, body: JSON.stringify({ kind: "change component", input: { ...at, component: "cleanup", kind: "job", was, will: { ...was, database: false, schedule: "" } } }) });
});

test("the last one at the address of the environments stays there", async () => {
  service([web, cleanup_]);
  change("web");
  await pick("none");
  expect(await screen.findByText(text("component.nowhere", { name: "web" }))).toBeTruthy();
  noStart();
  cleanup();
  service();
  change("web");
  await pick("none");
  expect(rows()).toEqual([[en["new.address"], "main", "none"]]);
  await start();
});

test("the access goes up first, and the same component starts on the way back", async () => {
  service(undefined, { status: 409, body: { error: "needs write" } });
  const first = add();
  await type(en["new.component.name"], "shop");
  fireEvent.click(await start());
  await waitFor(() => expect(first).toHaveBeenCalledWith(`/api/connections/github/raise?for=task&back=${encodeURIComponent(addComponentPath("loja"))}`));
  cleanup();
  const sent = service();
  const leave = add("?github=raised");
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(JSON.parse(sent.find((s) => s.url === TASKS_API)!.body).input.component.name).toBe("shop");
  expect((screen.getByLabelText(en["new.component.name"]) as HTMLInputElement).value).toBe("shop");
});

test("the project has the way to both, and one that is not in the file does not change", async () => {
  service();
  shown(<Project project="loja" />);
  expect((await screen.findByRole("link", { name: text("change.title", { name: "web" }) })).getAttribute("href")).toBe(changeComponentPath("loja", "web"));
  expect(screen.getByRole("link", { name: "+ " + en["new.component.add"] }).getAttribute("href")).toBe(addComponentPath("loja"));
  cleanup();
  service();
  change("gone");
  expect(await screen.findByText(text("change.notThere", { name: "gone" }))).toBeTruthy();
});
