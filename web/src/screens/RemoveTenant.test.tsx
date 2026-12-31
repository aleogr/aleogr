import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import type { Connection } from "./Connections";
import { Environment } from "./Environment";
import { guestsApi } from "./Guests";
import { CLOUD_API, DOORS_API, PROJECTS_API } from "./Overview";
import { REMOVE_TENANT_KEY, RemoveTenant, removeTenantAsked, removeTenantPath } from "./RemoveTenant";
import { TASKS_API, TASKS_PLAN_API } from "./starting";
import { Tenant } from "./Tenant";

beforeEach(() => window.sessionStorage.clear());
afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) => en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));
const page = "/console/projects/loja/uat/tenant/acme/remove";
const at = "acme-loja-uat.aleogr.dev";
const one = (name: string) => ({ name, services: "shared", database: "shared", versions: "system" });
const projects = (tenants: string[]) => ({
  projects: [
    {
      repository: { owner: "example-org", name: "loja-repo", link: "" },
      file: {
        found: true,
        valid: true,
        content: {
          name: "loja",
          displayName: "Loja",
          components: [{ name: "web", kind: "service", address: "main" }],
          environments: [
            { name: "uat", region: "us-central1", versions: { source: "latest" }, access: "closed", address: { kind: "aleogr" }, database: { instance: "shared" }, tenants: tenants.map(one) },
          ],
        },
      },
    },
  ],
});
const cloud = (dedicated: unknown[] = []) => ({
  projects: [{ name: "loja", environments: [{ name: "uat", box: { id: "aleogr-uat-loja-a1b2" }, components: [], shared: [], tenants: dedicated, notManaged: [], notRead: [] }] }],
});
const own = { address: "loja-uat.aleogr.dev", name: "aleogr-uat-loja", project: "loja", environment: "uat", closed: true };
const its = { ...own, address: at };
const kept = { project: "loja", environment: "uat", tenant: "acme", address: at };
const input = { owner: "example-org", name: "loja-repo", project: "loja", environment: "uat", tenant: "acme" };
const outPlan = { name: "x", before: [{ what: "Take the tenant acme out", where: "GitHub" }], steps: ["a"], needs: [{ vendor: "github", write: true }] };
const removePlan = {
  name: "Remove acme",
  before: [{ what: "Address acme-loja-uat", where: "Cloudflare", back: "No, never" }],
  stays: [{ what: "The data of acme", where: "Google Cloud", until: "While uat exists" }, { what: "uat", where: "Google Cloud" }],
  cost: "No cost",
  steps: ["a"],
  needs: [{ vendor: "gcp", write: true }],
};
const connections = [{ vendor: "gcp", status: "connected", access: "read" }] as Connection[];

type World = { file?: string[]; doors?: unknown[]; lists?: unknown[]; dedicated?: unknown[]; start?: { status: number; body: unknown }; guests?: string[] };
function service({ file = [], doors = [own, its], lists = [kept], dedicated, start = { status: 201, body: { id: "t1" } }, guests = ["bia@example.com", "caio@example.com"] }: World = {}) {
  const sent: { url: string; body: string }[] = [];
  const answers: Record<string, { status: number; body: unknown }> = {
    [PROJECTS_API]: { status: 200, body: projects(file) },
    [CLOUD_API]: { status: 200, body: cloud(dedicated) },
    [DOORS_API]: { status: 200, body: { doors, lists } },
    [guestsApi("loja", "uat", "acme")]: { status: 200, body: { guests: guests.map((email) => ({ email })), others: 0, signIns: true, used: 3, seats: 50, environment: 1 } },
    [TASKS_API]: start,
  };
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    if (init?.method === "POST") sent.push({ url, body: String(init.body) });
    const a = url === TASKS_PLAN_API ? { status: 200, body: String(init?.body).includes("take tenant out") ? outPlan : removePlan } : (answers[url] ?? { status: 500, body: {} });
    return Promise.resolve(new Response(JSON.stringify(a.body), { status: a.status }));
  });
  return sent;
}
function open(search = "") {
  const leave = vi.fn();
  render(
    <I18nProvider>
      <RemoveTenant project="loja" environment="uat" tenant="acme" connections={connections} search={search} leave={leave} />
    </I18nProvider>,
  );
  return leave;
}
const title = text("remove.title", { name: "acme" });
const wanted = (more: object) => JSON.stringify({ kind: "remove tenant", input: { ...input, ...more } });

test("the page is asked for under the tenant", () => {
  expect(removeTenantPath("loja", "uat", "acme")).toBe(page);
  expect(removeTenantAsked(page)).toEqual({ project: "loja", environment: "uat", tenant: "acme" });
  expect(removeTenantAsked("/console/projects/loja/uat/tenant/acme")).toBeNull();
});

test("in the file, the first step is the pull request, with nothing to type", async () => {
  const sent = service({ file: ["acme"] });
  const leave = open();
  expect(await screen.findByText(text("remove.step", { step: 1 }))).toBeTruthy();
  expect(await screen.findByText("Take the tenant acme out")).toBeTruthy();
  expect(screen.queryByRole("textbox")).toBeNull();
  expect(screen.queryByRole("button", { name: title })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: en["automation.start"] }));
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(sent[1]).toEqual({ url: TASKS_API, body: JSON.stringify({ kind: "take tenant out", input }) });
});

test("out of the file, what goes and what stays is shown, and the name is typed", async () => {
  const sent = service();
  const leave = open();
  expect(await screen.findByText(text("remove.step", { step: 2 }))).toBeTruthy();
  const goes = within(await screen.findByRole("region", { name: en["remove.goes"] }));
  expect(goes.getByText("No, never")).toBeTruthy();
  const stays = within(screen.getByRole("region", { name: en["remove.stays"] }));
  expect(stays.getByText("While uat exists")).toBeTruthy();
  expect(stays.getByText(en["remove.noEnd"])).toBeTruthy();
  const button = screen.getByRole("button", { name: title }) as HTMLButtonElement;
  const name = screen.getByLabelText(text("remove.type", { name: "acme" }));
  expect(button.disabled).toBe(true);
  fireEvent.change(name, { target: { value: "acm" } });
  expect(button.disabled).toBe(true);
  fireEvent.change(name, { target: { value: "acme" } });
  fireEvent.click(button);
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  const body = wanted({ stands: true, guests: 2, database: true });
  expect(sent).toEqual([
    { url: TASKS_PLAN_API, body },
    { url: TASKS_API, body },
  ]);
  // No guest is named in what is sent, which the notebook keeps.
  expect(body).not.toContain("@");
});

test("a list left with no address is still removed", async () => {
  const sent = service({ doors: [own], guests: [] });
  open();
  await waitFor(() => expect(sent).toHaveLength(1));
  expect(sent[0].body).toBe(wanted({ stands: false, guests: 0, database: true }));
});

test("the access goes up first, and the same removal starts on the way back", async () => {
  service({ start: { status: 409, body: { error: "needs write" } } });
  const first = open();
  fireEvent.change(await screen.findByLabelText(text("remove.type", { name: "acme" })), { target: { value: "acme" } });
  fireEvent.click(screen.getByRole("button", { name: title }));
  await waitFor(() => expect(first).toHaveBeenCalledWith(`/api/connections/gcp/raise?for=task&back=${encodeURIComponent(page)}`));
  const body = wanted({ stands: true, guests: 2, database: true });
  expect(window.sessionStorage.getItem(REMOVE_TENANT_KEY)).toBe(body);
  cleanup();
  const sent = service();
  const leave = open("?gcp=raised");
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(sent.filter((s) => s.url === TASKS_API)).toEqual([{ url: TASKS_API, body }]);
});

test("nothing starts when nothing is left, or when it has resources of its own", async () => {
  let sent = service({ doors: [own], lists: [] });
  open();
  expect(await screen.findByText(text("remove.tenant.none", { name: "acme" }))).toBeTruthy();
  expect(screen.queryByRole("button")).toBeNull();
  cleanup();
  const before = sent;
  sent = service({ file: ["acme"], dedicated: [{ name: "acme", resources: [{ id: "x", kind: "service", name: "x", status: "fine" }] }] });
  open();
  expect(await screen.findByText(text("remove.tenant.dedicated", { name: "acme" }))).toBeTruthy();
  expect([...before, ...sent]).toEqual([]);
});

const tenantScreen = (world: World) => {
  service(world);
  render(
    <I18nProvider>
      <Tenant project="loja" environment="uat" tenant="acme" />
    </I18nProvider>,
  );
};

test("the tenant has the button while it is in the file, and is finished after", async () => {
  tenantScreen({ file: ["acme"] });
  expect((await screen.findByRole("link", { name: en.remove })).getAttribute("href")).toBe(page);
  expect(screen.queryByRole("link", { name: en["remove.finish"] })).toBeNull();
  cleanup();
  // What it still has goes on being shown.
  tenantScreen({});
  expect((await screen.findByRole("link", { name: en["remove.finish"] })).getAttribute("href")).toBe(page);
  expect(screen.queryByRole("link", { name: en.remove })).toBeNull();
  expect(screen.getByText(en["remove.tenant.goesOn"])).toBeTruthy();
  expect(screen.getByRole("link", { name: at })).toBeTruthy();
  expect(await screen.findByText("bia@example.com")).toBeTruthy();
  cleanup();
  tenantScreen({ doors: [own] });
  expect(await screen.findByText(en["remove.tenant.list"])).toBeTruthy();
  expect(screen.queryByRole("link", { name: at })).toBeNull();
});

test("the environment goes on listing a tenant whose removal is not over", async () => {
  service({ file: ["bistro"] });
  render(
    <I18nProvider>
      <Environment project="loja" environment="uat" connections={connections} />
    </I18nProvider>,
  );
  const list = within(await screen.findByRole("group", { name: en["overview.column.tenants"] }));
  expect(await list.findByRole("link", { name: "acme" })).toBeTruthy();
  expect(list.getByRole("link", { name: at })).toBeTruthy();
  expect(list.getByText(en["overview.status.notInFile"])).toBeTruthy();
  expect(screen.getByText(text("remove.tenant.left", { name: "acme" }))).toBeTruthy();
  expect(screen.getByRole("link", { name: en["remove.finish"] }).getAttribute("href")).toBe(page);
});
