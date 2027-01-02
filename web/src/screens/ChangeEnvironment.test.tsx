import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { CHANGE_ENVIRONMENT_KEY, ChangeEnvironment, changeEnvironmentAsked, changeEnvironmentPath } from "./ChangeEnvironment";
import type { Connection } from "./Connections";
import { Environment } from "./Environment";
import { CLOUD_API, DOORS_API, PROJECTS_API } from "./Overview";
import { TASKS_API, TASKS_PLAN_API } from "./starting";

beforeEach(() => window.sessionStorage.clear());
afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) => en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));
const env = (name: string, from = "", more: Record<string, unknown> = {}) => ({
  name,
  region: "us-central1",
  versions: from ? { source: "promoted", from, confirm: name === "prd" } : { source: "latest" },
  alias: false,
  ...more,
});
const connections = [{ vendor: "github", status: "connected", access: "read" }] as Connection[];
const plan = { name: "x", before: [{ what: "Change 1 property", where: "GitHub" }], cost: "No cost", steps: ["a"], needs: [{ vendor: "github", write: true }] };
function service(environments: unknown[] = [env("dev"), env("uat", "dev")], start: { status: number; body: unknown } = { status: 201, body: { id: "t1" } }) {
  const sent: { url: string; body: string }[] = [];
  const answers: Record<string, { status: number; body: unknown }> = {
    [PROJECTS_API]: {
      status: 200,
      body: { projects: [{ repository: { owner: "example-org", name: "loja-repo", link: "https://github.example/loja" }, file: { found: true, valid: true, content: { name: "loja", displayName: "Loja", components: [], environments } } }] },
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
function open(environment = "uat", search = "") {
  const leave = vi.fn();
  render(
    <I18nProvider>
      <ChangeEnvironment project="loja" environment={environment} connections={connections} search={search} leave={leave} />
    </I18nProvider>,
  );
  return leave;
}
const toggle = async (name: string) => fireEvent.click(await screen.findByRole("switch", { name: new RegExp("^" + name) }));
const start = () => screen.findByRole("button", { name: en["automation.start"] });
const rows = () =>
  within(screen.getByRole("region", { name: en["change.what"] }))
    .getAllByRole("row")
    .slice(1)
    .map((r) => within(r).getAllByRole("cell").map((c) => c.textContent));
const input = (was: unknown, will: unknown, environment = "uat") => ({ owner: "example-org", name: "loja-repo", project: "loja", environment, was, will });
const fromDev = { from: "dev", confirm: false, alias: false };

test("the address names the project and the environment", () => {
  expect(changeEnvironmentAsked(changeEnvironmentPath("loja", "uat"))).toEqual({ project: "loja", environment: "uat" });
  expect(changeEnvironmentAsked("/console/projects/loja/uat")).toBeNull();
});

test("the form comes filled in, and nothing starts before something changes", async () => {
  const sent = service();
  open();
  expect(((await screen.findByLabelText(en["new.versions.fromWhich"])) as HTMLSelectElement).value).toBe("dev");
  expect(screen.getByText("us-central1")).toBeTruthy();
  // The name and the region are text, with the reason.
  expect(screen.queryByRole("textbox")).toBeNull();
  expect(screen.getByText(en["change.fixed"])).toBeTruthy();
  expect(screen.getByText(en["change.nothing"])).toBeTruthy();
  expect(screen.queryByRole("button", { name: en["automation.start"] })).toBeNull();
  await toggle(en["new.versions.confirm"]);
  expect(rows()).toEqual([[en["new.versions.confirm"], "No", "Yes"]]);
  await start();
  // Back to what it was, there is nothing to start again.
  await toggle(en["new.versions.confirm"]);
  expect(screen.queryByRole("button", { name: en["automation.start"] })).toBeNull();
  expect(screen.queryByRole("region", { name: en["change.what"] })).toBeNull();
  expect(sent.every((s) => s.url === TASKS_PLAN_API)).toBe(true);
});

test("what is shown is what starts, with what it was", async () => {
  const sent = service();
  const leave = open();
  await toggle(en["new.versions.confirm"]);
  await toggle(en["new.alias"]);
  expect(rows()).toEqual([
    [en["new.versions.confirm"], "No", "Yes"],
    [en["new.alias"], en["change.alias.none"], text("change.alias.here", { project: "loja", name: "uat" })],
  ]);
  fireEvent.click(await start());
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(sent.at(-1)).toEqual({ url: TASKS_API, body: JSON.stringify({ kind: "change environment", input: input(fromDev, { from: "dev", confirm: true, alias: true }) }) });
});

test("from promoted to the newest, its own yes goes along without being told apart", async () => {
  const sent = service([env("dev"), env("uat", "dev", { versions: { source: "promoted", from: "dev", confirm: true } })]);
  open();
  fireEvent.click(await screen.findByRole("radio", { name: en["new.versions.latest"] }));
  expect(rows()).toEqual([[en["new.versions"], text("new.versions.from", { from: "dev" }), en["new.versions.always"]]]);
  await start();
  expect(JSON.parse(sent.at(-1)!.body).input.will).toEqual({ from: "", confirm: false, alias: false });
});

test("one that gives versions to all the others cannot receive them", async () => {
  service([env("dev"), env("uat", "dev"), env("qa", "uat")]);
  open("dev");
  fireEvent.click(await screen.findByRole("radio", { name: en["new.versions.promoted"] }));
  expect(screen.getByText(text("change.noneToPromote", { name: "dev" }))).toBeTruthy();
  expect(screen.getByText(en["change.missing"])).toBeTruthy();
  expect(screen.queryByRole("button", { name: en["automation.start"] })).toBeNull();
  cleanup();
  // uat may come from dev only: qa comes from it.
  service([env("dev"), env("uat", "dev"), env("qa", "uat")]);
  open("uat");
  const from = await screen.findByLabelText(en["new.versions.fromWhich"]);
  expect(within(from).getAllByRole("option").map((o) => o.textContent)).toEqual(["dev"]);
});

test("the alias another has is not taken from it", async () => {
  service([env("dev", "", { alias: true }), env("uat", "dev")]);
  open();
  await toggle(en["new.alias"]);
  expect(screen.getByText(text("new.alias.taken", { name: "dev" }))).toBeTruthy();
  expect(screen.queryByRole("button", { name: en["automation.start"] })).toBeNull();
});

test("prd receives only promoted versions, always with its own yes", async () => {
  const sent = service([env("dev"), env("uat", "dev"), env("prd", "uat")]);
  open("prd");
  fireEvent.change(await screen.findByLabelText(en["new.versions.fromWhich"]), { target: { value: "dev" } });
  expect(screen.queryByRole("radio")).toBeNull();
  expect(screen.getByText(en["new.versions.confirm.always"])).toBeTruthy();
  await start();
  expect(JSON.parse(sent.at(-1)!.body).input.will).toEqual({ from: "dev", confirm: true, alias: false });
});

test("the access goes up first, and the same change starts on the way back", async () => {
  service(undefined, { status: 409, body: { error: "needs write" } });
  const first = open();
  await toggle(en["new.versions.confirm"]);
  fireEvent.click(await start());
  await waitFor(() => expect(first).toHaveBeenCalledWith(`/api/connections/github/raise?for=task&back=${encodeURIComponent(changeEnvironmentPath("loja", "uat"))}`));
  const kept = window.sessionStorage.getItem(CHANGE_ENVIRONMENT_KEY);
  cleanup();
  const sent = service();
  const leave = open("uat", "?github=raised");
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(sent.filter((s) => s.url === TASKS_API)).toEqual([{ url: TASKS_API, body: kept }]);
  // What it shows meanwhile is what was asked.
  expect(rows()).toEqual([[en["new.versions.confirm"], "No", "Yes"]]);
});

test("out of the file there is nothing to change, and the environment has the button", async () => {
  service([env("dev")]);
  open();
  expect(await screen.findByText(text("change.notThere", { name: "uat" }))).toBeTruthy();
  expect(screen.queryByRole("switch")).toBeNull();
  cleanup();
  service();
  render(
    <I18nProvider>
      <Environment project="loja" environment="uat" />
    </I18nProvider>,
  );
  const links = [await screen.findByRole("link", { name: text("remove.title", { name: "uat" }) }), screen.getByRole("link", { name: text("change.title", { name: "uat" }) })];
  expect(links[1].getAttribute("href")).toBe(changeEnvironmentPath("loja", "uat"));
  // Remove, then Change.
  expect(links[0].compareDocumentPosition(links[1]) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
});

test("once the project is open on its own domain, the alias is no longer asked", async () => {
  service();
  const before = globalThis.fetch;
  const doors = [{ address: "loja.aleogr.dev", name: "aleogr-prd-loja", project: "loja", environment: "prd", closed: false, to: "loja.com.br" }];
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => (url === DOORS_API ? Promise.resolve(new Response(JSON.stringify({ doors }))) : before(url, init)));
  open();
  await screen.findByLabelText(en["new.versions.fromWhich"]);
  await waitFor(() => expect(screen.queryByRole("switch", { name: new RegExp(en["new.alias"]) })).toBeNull());
  expect(screen.getByRole("switch", { name: new RegExp(en["new.versions.confirm"]) })).toBeTruthy();
});
