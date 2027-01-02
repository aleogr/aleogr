import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import type { Connection } from "./Connections";
import { Environment } from "./Environment";
import { CLOUD_API, DOORS_API, PROJECTS_API } from "./Overview";
import { Project } from "./Project";
import { REMOVE_ENVIRONMENT_KEY, RemoveEnvironment, environmentLeftApi, removeEnvironmentAsked, removeEnvironmentPath } from "./RemoveEnvironment";
import { PROJECT_OUT_KEY, RemoveProject, removeProjectAsked, removeProjectPath } from "./RemoveProject";
import { TASKS_API, TASKS_PLAN_API } from "./starting";

beforeEach(() => window.sessionStorage.clear());
afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) => en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));
const dev = { name: "dev", versions: { source: "latest" }, address: { kind: "aleogr" }, access: "closed" };
const uat = { name: "uat", versions: { source: "promoted", from: "dev" }, address: { kind: "aleogr" }, access: "closed" };
const box = (name: string, image = `us/aleogr-${name}-loja-a1b2/loja/web@sha256:aa`, variables: string[] = []) => ({
  name,
  box: { id: `aleogr-${name}-loja-a1b2`, link: `https://cloud.example/${name}` },
  components: [{ name: "web", resources: [{ id: `${name}-web`, kind: "service", name: "loja-web", status: "fine", fields: { version: image, variables } }] }],
  shared: [],
  tenants: [],
  notManaged: [],
  notRead: [],
});
const has = { box: "aleogr-uat-loja-a1b2", services: 1, jobs: 0, stands: true, list: true, guests: 2, tenants: [], others: ["dev"] };
const connections = [{ vendor: "gcp", status: "connected", access: "read" }] as Connection[];
const proposal = { name: "x", before: [{ what: "Out of the file", where: "GitHub" }], cost: "No cost", steps: ["a"], needs: [{ vendor: "github", write: true }] };
const removal = { ...proposal, before: [{ what: "Box", where: "Google Cloud", back: "Until then" }], stays: [{ what: "The code", where: "GitHub", until: "Always" }] };

type World = { file?: unknown[] | null; boxes?: unknown[]; way?: unknown[]; standing?: unknown; network?: boolean; unseen?: string[]; components?: unknown[]; status?: number; detail?: string; start?: { status: number; body: unknown }; doors?: unknown; cloudPlan?: unknown };
function service({ file = [dev, uat], boxes = [box("dev"), box("uat")], way = [], standing = has, network = true, unseen = [], components = [{ name: "web", kind: "service" }], status = 200, detail = "", start = { status: 201, body: { id: "t1" } }, doors = { doors: [] }, cloudPlan = removal }: World = {}) {
  const sent: { url: string; body: string }[] = [];
  const left = { status, body: status === 200 ? { has: standing, way, link: "https://cloud.example/box", network, unseen } : { error: "unavailable", detail } };
  const answers: Record<string, { status: number; body: unknown }> = {
    [PROJECTS_API]: {
      status: 200,
      body: {
        projects: file
          ? [{ repository: { owner: "example-org", name: "loja-repo", link: "https://github.example/loja" }, file: { found: true, valid: true, content: { name: "loja", displayName: "Loja", components, environments: file } } }]
          : [],
      },
    },
    [CLOUD_API]: { status: 200, body: { projects: [{ name: "loja", environments: boxes }] } },
    [DOORS_API]: { status: 200, body: doors },
    [environmentLeftApi("loja", "uat")]: left,
    [environmentLeftApi("loja", "dev")]: left,
    [TASKS_API]: start,
  };
  const reads: string[] = [];
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    if (init?.method === "POST") sent.push({ url, body: String(init.body) });
    else reads.push(url);
    const a = url === TASKS_PLAN_API ? { status: 200, body: String(init?.body).includes('"remove environment"') ? cloudPlan : proposal } : (answers[url] ?? { status: 500, body: {} });
    return Promise.resolve(new Response(JSON.stringify(a.body), { status: a.status }));
  });
  return { sent, reads };
}
const shown = (what: React.ReactNode) => render(<I18nProvider>{what}</I18nProvider>);
function open(environment = "uat", search = "") {
  const leave = vi.fn();
  shown(<RemoveEnvironment project="loja" environment={environment} connections={connections} search={search} leave={leave} />);
  return leave;
}
function openProject(search = "") {
  const leave = vi.fn();
  shown(<RemoveProject project="loja" connections={connections} search={search} leave={leave} />);
  return leave;
}
const input = { owner: "example-org", name: "loja-repo", project: "loja", environment: "uat" };
const title = text("remove.title", { name: "uat" });
const page = "/console/projects/loja/uat/remove";

test("the pages are asked for under the project, and no name is taken for another", () => {
  expect(removeEnvironmentPath("loja", "uat")).toBe(page);
  expect(removeEnvironmentAsked(page)).toEqual({ project: "loja", environment: "uat" });
  expect(removeEnvironmentAsked("/console/projects/loja/remove")).toBeNull();
  expect(removeProjectPath("loja")).toBe("/console/projects/loja/remove");
  expect(removeProjectAsked("/console/projects/loja/remove")).toBe("loja");
  expect(removeProjectAsked(page)).toBeNull();
});

test("in the file, the first step is the pull request, with nothing to type", async () => {
  const { sent } = service();
  const leave = open();
  expect(await screen.findByText(text("remove.step", { step: 1 }))).toBeTruthy();
  expect(screen.queryByRole("textbox")).toBeNull();
  expect(screen.queryByText(en["remove.inBox"])).toBeNull();
  fireEvent.click(await screen.findByRole("button", { name: en["automation.start"] }));
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(sent[1]).toEqual({ url: TASKS_API, body: JSON.stringify({ kind: "take environment out", input }) });
});

test("what the last copy costs is seen before the removal starts", async () => {
  const costly = { ...removal, cost: "About US$0.01", costNote: "The last copy needs the instance on" };
  const { sent } = service({ file: [dev], standing: { ...has, database: "loja_uat_a1b2", uses: true, stopped: true }, cloudPlan: costly });
  open();
  const cost = within(await screen.findByRole("region", { name: en["new.column.cost"] }));
  expect(cost.getByText("The last copy needs the instance on.")).toBeTruthy();
  expect(screen.getAllByRole("heading", { level: 3 }).map((h) => h.textContent)).toEqual([en["remove.goes"], en["remove.stays"], en["remove.inBox"], en["new.column.cost"], en["new.access"]]);
  const button = screen.getByRole("button", { name: title }) as HTMLButtonElement;
  fireEvent.change(screen.getByLabelText(text("remove.type", { name: "uat" })), { target: { value: "uat" } });
  expect(button.disabled).toBe(true);
  fireEvent.click(cost.getByRole("switch"));
  expect(button.disabled).toBe(false);
  fireEvent.click(button);
  await waitFor(() => expect(sent.some((s) => s.url === TASKS_API && s.body.includes('"stopped":true'))).toBe(true));
});

test("out of the file, the name is typed and what was shown is sent back", async () => {
  const { sent } = service({ file: [dev], unseen: ["Cloud Run jobs in me-central1"] });
  const leave = open();
  expect(await screen.findByText(text("remove.step", { step: 2 }))).toBeTruthy();
  expect(await screen.findByText("Until then")).toBeTruthy();
  const inBox = within(screen.getByRole("region", { name: en["remove.inBox"] }));
  expect(inBox.getByText(en["remove.inBox.network"], { exact: false })).toBeTruthy();
  expect(inBox.getByText(text("remove.inBox.unseen", { what: "Cloud Run jobs in me-central1" }), { exact: false })).toBeTruthy();
  expect(inBox.getByRole("link").getAttribute("href")).toBe("https://cloud.example/box");
  // In the order of the page: what goes, what stays, the box, the access.
  expect(screen.getAllByRole("heading", { level: 3 }).map((h) => h.textContent)).toEqual([en["remove.goes"], en["remove.stays"], en["remove.inBox"], en["new.access"]]);
  const button = screen.getByRole("button", { name: title }) as HTMLButtonElement;
  expect(button.disabled).toBe(true);
  fireEvent.change(screen.getByLabelText(text("remove.type", { name: "uat" })), { target: { value: "uat" } });
  fireEvent.click(button);
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(sent[1]).toEqual({ url: TASKS_API, body: JSON.stringify({ kind: "remove environment", input: { ...input, has } }) });
});

test("the access goes up first, and the same removal starts on the way back", async () => {
  service({ file: [dev], start: { status: 409, body: { error: "needs write" } } });
  const first = open();
  fireEvent.change(await screen.findByLabelText(text("remove.type", { name: "uat" })), { target: { value: "uat" } });
  fireEvent.click(screen.getByRole("button", { name: title }));
  await waitFor(() => expect(first).toHaveBeenCalledWith(`/api/connections/gcp/raise?for=task&back=${encodeURIComponent(page)}`));
  const kept = window.sessionStorage.getItem(REMOVE_ENVIRONMENT_KEY);
  cleanup();
  const { sent } = service({ file: [dev] });
  const leave = open("uat", "?gcp=raised");
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(sent.filter((s) => s.url === TASKS_API)).toEqual([{ url: TASKS_API, body: kept }]);
});

test("what is in the way is listed with what to do, and nothing starts", async () => {
  const { sent, reads } = service({
    way: [
      { what: "Environment uat", why: "It runs versions kept in the box of dev", environment: "uat" },
      { what: "Cloud Storage bucket old-photos, in the box of dev", why: "The console did not make it", link: "https://cloud.example/old-photos" },
      { what: "Database loja_dev_a1b2", why: "Not yet", do: "Nothing for now" },
    ],
  });
  open("dev");
  expect((await screen.findByRole("alert")).textContent).toBe(text("remove.environment.way", { name: "dev" }));
  const rows = screen.getAllByRole("row").slice(1);
  // uat is there once, by what the file says.
  expect(rows.map((r) => within(r).getAllByRole("cell")[0].textContent)).toEqual(["Environment uat", "Cloud Storage bucket old-photos, in the box of dev", "Database loja_dev_a1b2"]);
  expect(rows[0].textContent).toContain(text("remove.way.from", { name: "dev" }));
  expect(within(rows[0]).getByRole("link", { name: text("remove.way.first", { name: "uat" }) }).getAttribute("href")).toBe(page);
  expect(within(rows[1]).getByRole("link").getAttribute("href")).toBe("https://cloud.example/old-photos");
  expect(rows[2].textContent).toContain("Nothing for now");
  const before = reads.length;
  fireEvent.click(screen.getByRole("button", { name: en["frame.again"] }));
  await waitFor(() => expect(reads.length).toBeGreaterThan(before));
  expect(sent).toEqual([]);
});

test("gone, not read or without a file, the page says so and nothing starts", async () => {
  for (const [world, said] of [
    [{ file: [dev], standing: { ...has, box: "", stands: false, list: false } }, text("remove.environment.none", { name: "uat" })],
    [{ file: [dev], status: 424, detail: "jobs could not be read" }, text("remove.component.unread", { name: "uat", why: "jobs could not be read" })],
    [{ file: null }, en["remove.tenant.file"]],
  ] as const) {
    const { sent } = service(world as unknown as World);
    open();
    expect(await screen.findByText(said)).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
    expect(sent).toEqual([]);
    cleanup();
  }
});

test("the environment has its button, and between the two steps the way to finish", async () => {
  service();
  shown(<Environment project="loja" environment="uat" />);
  expect((await screen.findByRole("link", { name: title })).getAttribute("href")).toBe(page);
  cleanup();
  const at = (address: string) => ({ address, name: "aleogr-uat-loja", project: "loja", environment: "uat", closed: true });
  service({ file: [dev], boxes: [box("uat", undefined, ["DATABASE_USER"])], doors: { doors: [at("loja-uat.aleogr.dev"), at("acme-loja-uat.aleogr.dev")], lists: [] } });
  shown(<Environment project="loja" environment="uat" />);
  expect((await screen.findByRole("link", { name: en["remove.finish"] })).getAttribute("href")).toBe(page);
  expect(screen.getByText(en["environment.attention.notInFile"])).toBeTruthy();
  expect(screen.getByText(en["remove.environment.goesOn"])).toBeTruthy();
  expect(screen.queryByRole("link", { name: title })).toBeNull();
  // What it has goes on showing.
  await waitFor(() => expect(screen.getAllByRole("link", { name: "loja-uat.aleogr.dev" }).length).toBeGreaterThan(0));
  expect(screen.getByRole("link", { name: "acme-loja-uat.aleogr.dev" })).toBeTruthy();
  expect(screen.getByText("loja_uat_a1b2")).toBeTruthy();
});

test("the project has its button, and nothing to add when no environment is left", async () => {
  service();
  shown(<Project project="loja" />);
  expect((await screen.findByRole("link", { name: text("remove.title", { name: "loja" }) })).getAttribute("href")).toBe("/console/projects/loja/remove");
  cleanup();
  service({ file: [], boxes: [] });
  shown(<Project project="loja" />);
  await screen.findByRole("link", { name: text("remove.title", { name: "loja" }) });
  expect(screen.queryByText(en["project.add"], { exact: false })).toBeNull();
});

const parts = () =>
  within(screen.getByRole("region", { name: en["remove.project.left"] }))
    .getAllByRole("row")
    .slice(1)
    .map((r) => within(r).getAllByRole("cell").map((c) => c.textContent));

test("the page of the project says what is left, one environment at a time", async () => {
  service();
  openProject();
  await screen.findByText(en["remove.project.about"]);
  const name = (n: string) => text("remove.title", { name: n });
  expect(parts()).toEqual([
    [`1. ${text("remove.way.environment", { name: "uat" })}`, en["remove.project.both"], name("uat")],
    [`2. ${text("remove.way.environment", { name: "dev" })}`, text("remove.project.waits", { name: "uat", from: "dev" }), name("dev")],
    [`3. ${en["remove.project.file"]}`, en["remove.project.waitsAll"], en["remove.project.out"]],
  ]);
  expect(screen.getByRole("link", { name: name("uat") }).getAttribute("href")).toBe(page);
  expect((screen.getByRole("button", { name: name("dev") }) as HTMLButtonElement).disabled).toBe(true);
  expect((screen.getByRole("button", { name: en["remove.project.out"] }) as HTMLButtonElement).disabled).toBe(true);
  cleanup();
  // Halfway out, it comes first, and dev still waits for what runs its images.
  service({ file: [dev], boxes: [box("dev"), box("uat", "us/aleogr-dev-loja-a1b2/loja/web@sha256:aa")] });
  openProject();
  expect((await screen.findByRole("link", { name: en["remove.finish"] })).getAttribute("href")).toBe(page);
  expect(parts()[0][1]).toBe(en["remove.project.halfway"]);
  expect(parts()[1][1]).toBe(text("remove.project.waits", { name: "uat", from: "dev" }));
  // No component uses a database: there is no copy to speak of.
  expect(screen.queryByText(en["remove.project.copies"])).toBeNull();
  // The repository stays, and its page is one click away.
  expect(screen.getByRole("link", { name: en["remove.project.archive"] }).getAttribute("href")).toBe("https://github.example/loja/settings");
  cleanup();
  service({ components: [{ name: "web", kind: "service", database: "project" }] });
  openProject();
  expect(await screen.findByText(en["remove.project.copies"])).toBeTruthy();
});

test("with no environment left, the files are taken out by a pull request", async () => {
  const { sent } = service({ file: [], boxes: [] });
  const leave = openProject();
  fireEvent.click(await screen.findByRole("button", { name: en["remove.project.out"] }));
  fireEvent.click(await screen.findByRole("button", { name: en["automation.start"] }));
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  const body = JSON.stringify({ kind: "take project out", input: { owner: "example-org", name: "loja-repo", project: "loja" } });
  expect(sent[1]).toEqual({ url: TASKS_API, body });
  cleanup();
  // Back from GitHub, the same one starts.
  window.sessionStorage.setItem(PROJECT_OUT_KEY, body);
  const again = service({ file: [], boxes: [] });
  const then = openProject("?github=raised");
  await waitFor(() => expect(then).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(again.sent.filter((s) => s.url === TASKS_API)).toEqual([{ url: TASKS_API, body }]);
});

test("a domain of the project that still answers is not nothing left", async () => {
  service({ file: [dev], standing: { ...has, box: "", stands: false, list: false, domain: "loja.com.br" } } as unknown as World);
  open();
  expect(await screen.findByRole("button", { name: text("remove.title", { name: "uat" }) })).toBeTruthy();
});
