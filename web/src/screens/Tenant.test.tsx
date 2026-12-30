import { afterEach, expect, test, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { guestsApi, type GuestsAnswer } from "./Guests";
import { CLOUD_API, DOORS_API, PROJECTS_API } from "./Overview";
import { Tenant, tenantAsked } from "./Tenant";
import { tenantAddressPath, tenantPath } from "./TenantAddress";

afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) => en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));
const at = "acme-loja-uat.aleogr.dev";
const projects = (access = "closed") => ({
  projects: [
    {
      repository: { owner: "example-org", name: "loja", link: "" },
      file: {
        found: true,
        valid: true,
        content: {
          name: "loja",
          displayName: "Loja do Bairro",
          components: [{ name: "help", kind: "static" }],
          environments: [
            { name: "uat", access, address: { kind: "aleogr" }, database: { instance: "shared" }, tenants: [{ name: "acme", services: "shared", database: "shared" }] },
          ],
        },
      },
    },
  ],
});
const resource = (name: string, kind: string, status = "fine") => ({ id: name, kind, name, status, fields: { version: "registry.example/loja/x:1.4.0" } });
const cloud = {
  projects: [
    {
      name: "loja",
      environments: [
        {
          name: "uat",
          box: { id: "aleogr-uat-loja-c2d3" },
          shared: [resource("loja", "image registry")],
          components: [
            { name: "api", resources: [resource("loja-api", "service", "needs attention")] },
            { name: "help", resources: [resource("loja-help", "service")] },
          ],
          tenants: [],
        },
      ],
    },
    { name: "shared", environments: [{ name: "platform", box: { id: "aleogr-shared-k7m2" }, shared: [{ ...resource("shared", "database instance", "stopped"), fields: { on: false } }] }] },
  ],
};
const own = { address: "loja-uat.aleogr.dev", name: "aleogr-uat-loja", project: "loja", environment: "uat", closed: true };
const its = { ...own, address: at };
const list: GuestsAnswer = { guests: [], others: 0, signIns: true, used: 1, seats: 50, environment: 2 };

function open({ doors = [own, its], tenant = "acme", access = "closed", guests = list }: { doors?: unknown[]; tenant?: string; access?: string; guests?: GuestsAnswer } = {}) {
  const sent: string[] = [];
  const answers: Record<string, unknown> = {
    [PROJECTS_API]: projects(access),
    [CLOUD_API]: cloud,
    [DOORS_API]: { doors },
    [guestsApi("loja", "uat", "acme")]: guests,
  };
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    if (init?.method === "POST") sent.push(String(init.body));
    const body = init?.method === "POST" ? { ...guests, guests: [{ email: "bia@example.com" }] } : answers[url];
    return Promise.resolve({ ok: !!body, status: body ? 200 : 500, json: () => Promise.resolve(body) });
  });
  render(
    <I18nProvider>
      <Tenant project="loja" environment="uat" tenant={tenant} />
    </I18nProvider>,
  );
  return sent;
}
const part = async (name: string) => within(await screen.findByRole("group", { name }));

test("the screen is asked for under the environment, and is not the page of its address", () => {
  expect(tenantAsked(tenantPath("loja", "uat", "acme"))).toEqual({ project: "loja", environment: "uat", tenant: "acme" });
  expect(tenantAsked(tenantAddressPath("loja", "uat", "acme"))).toBeNull();
  expect(tenantAsked("/console/projects/loja/uat")).toBeNull();
});

test("what it shares has the status of the system, and only its address is its own", async () => {
  open();
  const shared = await part(en["tenant.shared"]);
  const rows = shared.getAllByRole("row").map((r) => r.textContent ?? "");
  expect(rows).toHaveLength(4);
  expect(rows[1]).toContain(en["status.needs attention"]);
  expect(rows[2]).toContain(en["resource.kind.static site"]);
  expect(rows[3]).toContain("loja_uat_c2d3");
  expect(rows[3]).toContain(en["status.stopped"]);
  const only = await part(en["tenant.only"]);
  expect((await only.findByRole("link", { name: at })).getAttribute("href")).toBe(`https://${at}`);
  expect(only.getAllByRole("row")).toHaveLength(2);
  // What fails for the system is not said as a problem of this tenant alone.
  expect(screen.queryByRole("heading", { name: en["overview.attention"] })).toBeNull();
});

test("its guests are apart from the ones of the environment, which are counted", async () => {
  const sent = open();
  expect(await screen.findByRole("heading", { name: en["guests.tenant"] })).toBeTruthy();
  expect(await screen.findByText(text("guests.tenant.environment", { environment: "uat", count: 2 }))).toBeTruthy();
  const link = screen.getByRole("link", { name: text("guests.tenant.environment.link", { environment: "uat" }) });
  expect(link.getAttribute("href")).toBe("/console/projects/loja/uat#environment-guests");
  fireEvent.click(screen.getByRole("button", { name: new RegExp(en["guests.tenant.add.first"]) }));
  fireEvent.change(screen.getByLabelText(en["guests.email"]), { target: { value: "bia@example.com" } });
  fireEvent.click(screen.getByRole("button", { name: en["guests.add.do"] }));
  await waitFor(() => expect(sent).toEqual([JSON.stringify({ project: "loja", environment: "uat", tenant: "acme", email: "bia@example.com" })]));
  expect(await screen.findByText(text("guests.added", { email: "bia@example.com", address: at }))).toBeTruthy();
});

test("without its address there is no guest list, and the button makes the address", async () => {
  open({ doors: [own] });
  const only = await part(en["tenant.only"]);
  expect((await only.findByRole("link", { name: en["tenant.address.make"] })).getAttribute("href")).toBe(tenantAddressPath("loja", "uat", "acme"));
  expect(screen.queryByRole("heading", { name: en["guests.tenant"] })).toBeNull();
});

test("without the address of the environment, it says what comes first", async () => {
  open({ doors: [] });
  const only = await part(en["tenant.only"]);
  expect(await only.findByText(text("tenant.address.absent", { environment: "uat" }))).toBeTruthy();
  expect(only.queryByRole("link", { name: en["tenant.address.make"] })).toBeNull();
});

test("an address left open in a closed environment asks for attention", async () => {
  open({ doors: [own, { ...its, closed: false }] });
  expect(await screen.findByText(text("environment.attention.open", { address: at }))).toBeTruthy();
});

test("a name nobody has is said", async () => {
  open({ tenant: "nobody" });
  expect(await screen.findByText(en["tenant.none"])).toBeTruthy();
});
