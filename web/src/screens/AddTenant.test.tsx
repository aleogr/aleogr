import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { ADD_TENANT_KEY, MAX_TENANTS, wrongName } from "./AddTenant";
import type { Connection } from "./Connections";
import { Environment } from "./Environment";
import { CLOUD_API, DOORS_API, PROJECTS_API } from "./Overview";
import { TASKS_API, TASKS_PLAN_API } from "./starting";

beforeEach(() => window.sessionStorage.clear());
afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) => en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));
const tenant = (name: string) => ({ name, services: "shared", database: "shared", versions: "system" });
const project = (tenants: string[], more: Record<string, unknown> = {}) => ({
  projects: [
    {
      repository: { owner: "example-org", name: "loja", link: "" },
      file: {
        found: true,
        valid: true,
        problems: [],
        content: {
          version: 1,
          name: "loja",
          displayName: "Loja",
          components: [{ name: "web", kind: "service" }],
          environments: [
            { name: "uat", region: "us-central1", versions: { source: "latest" }, access: "closed", address: { kind: "aleogr" }, tenants: tenants.map(tenant), ...more },
          ],
        },
      },
    },
  ],
  notRead: [],
});
const cloud = {
  projects: [{ name: "loja", environments: [{ name: "uat", box: { id: "aleogr-uat-loja-a1b2" }, components: [], shared: [], tenants: [], notManaged: [], notRead: [] }] }],
  mislabelled: [],
  notManaged: [],
};
const plan = { name: "Add the tenant acme to uat", before: [{ what: "Write the tenant acme", where: "GitHub" }], steps: ["a", "b", "c", "d"], needs: [{ vendor: "github", write: false }, { vendor: "github", write: true }] };
const connections: Connection[] = [{ family: "repository", vendor: "github", status: "connected", access: "read" } as Connection];
const wanted = JSON.stringify({ kind: "add tenant", input: { owner: "example-org", name: "loja", project: "loja", environment: "uat", tenant: "acme" } });

function open(projects: unknown, { doors = [], start = { status: 201, body: { id: "t1" } }, search = "" }: { doors?: unknown[]; start?: { status: number; body: unknown }; search?: string } = {}) {
  const sent: { url: string; body: string }[] = [];
  const answers: Record<string, { status: number; body: unknown }> = {
    [PROJECTS_API]: { status: 200, body: projects },
    [CLOUD_API]: { status: 200, body: cloud },
    [DOORS_API]: { status: 200, body: { doors } },
    [TASKS_PLAN_API]: { status: 200, body: plan },
    [TASKS_API]: start,
  };
  vi.stubGlobal(
    "fetch",
    vi.fn((url: string, init?: RequestInit) => {
      if (init?.method === "POST") sent.push({ url, body: String(init.body) });
      const a = answers[url] ?? { status: 500, body: {} };
      return Promise.resolve(new Response(JSON.stringify(a.body), { status: a.status }));
    }),
  );
  const leave = vi.fn();
  render(
    <I18nProvider>
      <Environment project="loja" environment="uat" connections={connections} search={search} leave={leave} />
    </I18nProvider>,
  );
  return { sent, leave };
}
const type = (name: string) => fireEvent.change(screen.getByLabelText(en["tenant.name"]), { target: { value: name } });
const press = (name: string) => fireEvent.click(screen.getByRole("button", { name }));
const add = async () => fireEvent.click(await screen.findByRole("button", { name: en["tenant.add"] }));

test("the rule of a tenant's name", () => {
  expect(wrongName("acme", [], [], ["uat"])).toBeNull();
  for (const bad of ["ac", "Acme", "a-c-me", "1acme", "a".repeat(15)]) expect(wrongName(bad, [], [], ["uat"])).toBe("tenant.name.bad");
  expect(wrongName("prd", [], [], ["uat"])).toBe("new.name.never");
  expect(wrongName("uat", [], [], ["dev"])).toBeNull();
  expect(wrongName("uat", [], [], ["uat"])).toBe("tenant.name.environment");
  expect(wrongName("acme", ["acme"], [], ["uat"])).toBe("tenant.name.taken");
  expect(wrongName("web", [], ["web"], ["uat"])).toBe("tenant.name.component");
});

test("a tenant is typed, shown and then proposed", async () => {
  const { sent, leave } = open(project([]));
  await add();
  type("acme");
  expect(screen.getByText("acme-loja-uat.aleogr.dev")).toBeTruthy();
  expect(screen.getByText(en["tenant.address.closed"])).toBeTruthy();
  expect(sent).toEqual([]);
  press(en["promote.next"]);
  expect(await screen.findByText("Write the tenant acme")).toBeTruthy();
  // The task reads and writes: reading alone is not enough.
  expect(screen.getByText(en["new.access.raised"])).toBeTruthy();
  expect(screen.getByRole("heading", { name: text("tenant.title", { name: "acme", environment: "uat" }) })).toBeTruthy();
  expect(sent).toEqual([{ url: TASKS_PLAN_API, body: wanted }]);
  press(en["automation.start"]);
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(sent[1]).toEqual({ url: TASKS_API, body: wanted });
});

test("a name that does not serve goes no further, and Cancel leaves nothing behind", async () => {
  const { sent } = open(project(["acme"]));
  await add();
  type("acme");
  press(en["promote.next"]);
  expect(screen.getByRole("alert").textContent).toBe(text("tenant.name.taken", { environment: "uat" }));
  type("web");
  press(en["promote.next"]);
  expect(screen.getByRole("alert").textContent).toBe(en["tenant.name.component"]);
  press(en["automation.cancel"]);
  await add();
  expect((screen.getByLabelText(en["tenant.name"]) as HTMLInputElement).value).toBe("");
  expect(screen.queryByRole("alert")).toBeNull();
  expect(sent).toEqual([]);
});

test("the access goes up first, and the task starts on the way back", async () => {
  const first = open(project([]), { start: { status: 409, body: { error: "needs write" } } });
  await add();
  type("acme");
  press(en["promote.next"]);
  await screen.findByText("Write the tenant acme");
  press(en["automation.start"]);
  await waitFor(() => expect(first.leave).toHaveBeenCalledWith("/api/connections/github/raise?for=task&back=%2Fconsole%2Fprojects%2Floja%2Fuat"));
  expect(window.sessionStorage.getItem(ADD_TENANT_KEY)).toBe(wanted);
});

test("back with the access raised, the same task starts", async () => {
  window.sessionStorage.setItem(ADD_TENANT_KEY, wanted);
  const { sent, leave } = open(project([]), { search: "?github=raised" });
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(sent.filter((s) => s.url === TASKS_API)).toEqual([{ url: TASKS_API, body: wanted }]);
});

test("back from another vendor, nothing of the tenant starts", async () => {
  window.sessionStorage.setItem(ADD_TENANT_KEY, wanted);
  const { sent } = open(project([]), { search: "?gcp=raised" });
  expect(await screen.findByRole("button", { name: en["tenant.add"] })).toBeTruthy();
  expect(sent).toEqual([]);
});

test("a closed environment with nine tenants is full; an open one is not", async () => {
  const nine = Array.from({ length: MAX_TENANTS }, (_, i) => `tenant${i + 1}`);
  open(project(nine));
  expect(await screen.findByText(text("tenant.full", { environment: "uat", max: MAX_TENANTS }))).toBeTruthy();
  expect(screen.queryByRole("button", { name: en["tenant.add"] })).toBeNull();
});

test("an open environment takes more", async () => {
  const nine = Array.from({ length: MAX_TENANTS }, (_, i) => `tenant${i + 1}`);
  open(project(nine, { access: "open", address: { kind: "own", domain: "loja.com.br", dns: "cloudflare" } }));
  await add();
  type("acme");
  expect(screen.getByText("acme.loja.com.br")).toBeTruthy();
  expect(screen.queryByText(en["tenant.address.closed"])).toBeNull();
});

test("a tenant whose address is not made says so", async () => {
  const door = (address: string) => ({ address, name: "aleogr-uat-loja", project: "loja", environment: "uat", closed: true });
  open(project(["acme", "beta"]), { doors: [door("loja-uat.aleogr.dev"), door("acme-loja-uat.aleogr.dev")] });
  const row = async (name: string) => within((await screen.findByRole("rowheader", { name })).closest("tr")!);
  await waitFor(async () => expect((await row("beta")).queryAllByText(en["environment.tenant.noAddress"]).length).toBeGreaterThan(0));
  expect((await row("acme")).queryByText(en["environment.tenant.noAddress"])).toBeNull();
});
