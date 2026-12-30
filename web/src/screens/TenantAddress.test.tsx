import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import type { Connection } from "./Connections";
import { Environment } from "./Environment";
import { CLOUD_API, DOORS_API, PROJECTS_API } from "./Overview";
import { TASKS_API, TASKS_PLAN_API } from "./starting";
import { TENANT_ADDRESS_KEY, TenantAddress, tenantAddressAsked, tenantAddressPath } from "./TenantAddress";

beforeEach(() => window.sessionStorage.clear());
afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) => en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));
const at = "/console/projects/loja/uat/tenant/acme/address";
const projects = {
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
            {
              name: "uat",
              region: "us-central1",
              versions: { source: "latest" },
              access: "closed",
              address: { kind: "aleogr" },
              tenants: [{ name: "acme", services: "shared", database: "none", versions: "system" }],
            },
          ],
        },
      },
    },
  ],
};
const cloud = {
  projects: [{ name: "loja", environments: [{ name: "uat", box: { id: "aleogr-uat-loja-a1b2" }, components: [], shared: [], tenants: [], notManaged: [], notRead: [] }] }],
};
const plan = { name: "Make the address of acme", before: [{ what: "Address acme-loja-uat", where: "Cloudflare" }], steps: ["a"], needs: [{ vendor: "gcp", write: true }] };
const connections = [{ vendor: "gcp", status: "connected", access: "read" }] as Connection[];
const wanted = JSON.stringify({ kind: "make tenant address", input: { owner: "example-org", name: "loja-repo", project: "loja", environment: "uat", tenant: "acme" } });
const own = { address: "loja-uat.aleogr.dev", name: "aleogr-uat-loja", project: "loja", environment: "uat", closed: true };

function service(doors: unknown[], start: { status: number; body: unknown } = { status: 201, body: { id: "t1" } }) {
  const sent: { url: string; body: string }[] = [];
  const answers: Record<string, { status: number; body: unknown }> = {
    [PROJECTS_API]: { status: 200, body: projects },
    [CLOUD_API]: { status: 200, body: cloud },
    [DOORS_API]: { status: 200, body: { doors } },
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
function open(tenant = "acme", search = "") {
  const leave = vi.fn();
  render(
    <I18nProvider>
      <TenantAddress project="loja" environment="uat" tenant={tenant} connections={connections} search={search} leave={leave} />
    </I18nProvider>,
  );
  return leave;
}
const table = async (doors: unknown[]) => {
  service(doors);
  render(
    <I18nProvider>
      <Environment project="loja" environment="uat" connections={connections} />
    </I18nProvider>,
  );
  return within(await screen.findByRole("group", { name: en["overview.column.tenants"] }));
};
const make = { name: en["tenant.address.make"] };

test("the page is asked for under the environment", () => {
  expect(tenantAddressPath("loja", "uat", "acme")).toBe(at);
  expect(tenantAddressAsked(at)).toEqual({ project: "loja", environment: "uat", tenant: "acme" });
  expect(tenantAddressAsked("/console/projects/loja/uat")).toBeNull();
});

test("a tenant with no address leads to the page that makes it; one that has it is a link to it", async () => {
  const without = await table([own]);
  expect((await without.findByRole("link", make)).getAttribute("href")).toBe(at);
  // Under the address, which is what it makes; the status says it is absent.
  const cells = without.getAllByRole("cell");
  expect(within(cells[0]).getByRole("link", make)).toBeTruthy();
  expect(within(cells[2]).getByText(en["environment.tenant.noAddress"])).toBeTruthy();
  cleanup();
  const having = await table([own, { ...own, address: "acme-loja-uat.aleogr.dev" }]);
  expect((await having.findByRole("link", { name: "acme-loja-uat.aleogr.dev" })).getAttribute("href")).toBe("https://acme-loja-uat.aleogr.dev");
  expect(having.queryByRole("link", make)).toBeNull();
});

test("without the address of the environment no button is offered, and an open address of a tenant asks for attention", async () => {
  const none = await table([]);
  expect(await none.findByText(en["environment.tenant.noAddress"])).toBeTruthy();
  expect(none.queryByRole("link", make)).toBeNull();
  cleanup();
  await table([own, { ...own, address: "acme-loja-uat.aleogr.dev", closed: false }]);
  expect(await screen.findByText(text("environment.attention.open", { address: "acme-loja-uat.aleogr.dev" }))).toBeTruthy();
});

test("the page shows what it makes and starts with one button", async () => {
  const sent = service([own]);
  const leave = open();
  expect(await screen.findByText("Address acme-loja-uat")).toBeTruthy();
  expect(screen.getByRole("heading", { level: 1, name: text("tenant.address.title", { name: "acme" }) })).toBeTruthy();
  expect(screen.getByRole("link", { name: en["automation.cancel"] }).getAttribute("href")).toBe("/console/projects/loja/uat");
  fireEvent.click(screen.getByRole("button", { name: en["automation.start"] }));
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(sent).toEqual([
    { url: TASKS_PLAN_API, body: wanted },
    { url: TASKS_API, body: wanted },
  ]);
});

test("the access goes up first, and the same task starts on the way back", async () => {
  service([own], { status: 409, body: { error: "needs write" } });
  const first = open();
  fireEvent.click(await screen.findByRole("button", { name: en["automation.start"] }));
  await waitFor(() => expect(first).toHaveBeenCalledWith(`/api/connections/gcp/raise?for=task&back=${encodeURIComponent(at)}`));
  expect(window.sessionStorage.getItem(TENANT_ADDRESS_KEY)).toBe(wanted);
  cleanup();
  const sent = service([own]);
  const leave = open("acme", "?gcp=raised");
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(sent.filter((s) => s.url === TASKS_API)).toEqual([{ url: TASKS_API, body: wanted }]);
});

test("a tenant the file does not have starts nothing", async () => {
  const sent = service([own]);
  open("bistro");
  expect(await screen.findByText(en["tenant.address.none"])).toBeTruthy();
  expect(screen.queryByRole("button", { name: en["automation.start"] })).toBeNull();
  expect(sent).toEqual([]);
});
