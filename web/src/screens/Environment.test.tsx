import { afterEach, expect, test, vi } from "vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { CONNECTIONS_PATH } from "./Connections";
import { COSTS_API } from "./Costs";
import { Environment, environmentAsked } from "./Environment";
import { guestsApi } from "./Guests";
import { CLOUD_API, DOORS_API, PROJECTS_API } from "./Overview";
import { counted, summarized, type Resource } from "./readings";

afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) =>
  en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));

const resource = (name: string, kind: string, status: string, more: Partial<Resource> = {}): Resource => ({
  id: name,
  kind,
  name,
  status,
  link: `https://cloud.example/${name}`,
  ...more,
});

const file = {
  version: 1,
  name: "loja",
  displayName: "Loja do Bairro",
  test: false,
  environments: [
    {
      name: "uat",
      region: "us-central1",
      versions: { source: "promoted", from: "dev", confirm: false },
      database: { instance: "shared" },
      access: "closed",
      address: { kind: "aleogr" },
      alias: false,
      tenants: [
        { name: "acme", services: "shared", database: "shared", versions: "system" },
        { name: "bazar", services: "shared", database: "shared", versions: "system" },
      ],
    },
    {
      name: "prd",
      region: "southamerica-east1",
      versions: { source: "promoted", from: "uat", confirm: true },
      database: { instance: "own" },
      access: "open",
      address: { kind: "own", domain: "loja.com.br" },
      alias: true,
      tenants: [{ name: "acme", services: "shared", database: "shared", versions: "system" }],
    },
  ],
};
const projects = {
  projects: [{ repository: { name: "loja", owner: "example-org", link: "https://github.example/example-org/loja" }, file: { found: true, valid: true, problems: [], content: file } }],
  notRead: [],
};
// uat in the cloud: a database for all, two components, something
// dedicated to one tenant and something made outside.
const uat = {
  name: "uat",
  box: { id: "aleogr-uat-loja-c2d3", link: "https://cloud.example/box" },
  shared: [resource("loja-uat", "database instance", "stopped", { said: "STOPPED", vendorKind: "Cloud SQL instance", fields: { on: false } })],
  components: [
    {
      name: "api",
      resources: [
        resource("loja-api", "service", "needs attention", {
          said: "CONDITION_FAILED",
          region: "us-central1",
          fields: {
            addresses: ["https://loja-api.example"],
            version: "registry.example/loja/api:1.4.0",
            variables: ["PUBLIC_URL"],
            secrets: [{ name: "DB_PASSWORD", secret: "loja-db" }],
          },
        }),
        resource("loja-api-migrate", "job", "fine", { said: "CONDITION_SUCCEEDED", fields: { version: "registry.example/loja/api:1.3.2" } }),
      ],
    },
    {
      name: "cleanup",
      resources: [
        resource("loja-cleanup", "scheduled job", "weird", {
          fields: { when: "0 3 * * *", timeZone: "UTC", lastRun: "2026-01-14T03:00:00Z", lastResult: "succeeded" },

        }),
      ],
    },
  ],
  tenants: [{ name: "acme", resources: [resource("loja-acme-api", "service", "fine")] }],
  notManaged: [resource("handmade", "queue", "fine", { vendorKind: "Pub/Sub topic" })],
  notRead: [{ what: "Secret Manager secrets", kind: "refused", why: "not allowed" }],
};
const cloud = { projects: [{ name: "loja", environments: [uat] }], mislabelled: [], notManaged: [] };
const costs = {
  able: true,
  from: "2026-01-01T00:00:00Z",
  projects: [{ name: "loja", environments: [{ name: "uat", box: "aleogr-uat-loja-c2d3", costs: [{ currency: "BRL", gross: 4_250_000, credits: 0, net: 4_250_000 }] }], total: [] }],
  total: [{ currency: "BRL", gross: 9_000_000, credits: 0, net: 9_000_000 }],
};

type Said = { status?: number; body?: unknown };
function service(said: Record<string, Said>) {
  vi.stubGlobal("fetch", (url: string) => {
    const { status = 200, body = {} } = said[url] ?? {};
    return Promise.resolve({ ok: status === 200, status, json: () => Promise.resolve(body) });
  });
}
const everything = { [PROJECTS_API]: { body: projects }, [CLOUD_API]: { body: cloud }, [COSTS_API]: { body: costs } };

function open(environment = "uat", project = "loja") {
  render(
    <I18nProvider>
      <Environment project={project} environment={environment} />
    </I18nProvider>,
  );
}
const part = (name: string) => within(screen.getByRole("region", { name }));
const rowOf = (name: string) => within(screen.getByRole("rowheader", { name }).closest("tr")!);
const value = (name: string) => screen.getByText(name, { selector: "dt" }).nextElementSibling!.textContent;

test("the address of an environment says its project and its name", () => {
  expect(environmentAsked("/console/projects/loja/uat")).toEqual({ project: "loja", environment: "uat" });
  expect(environmentAsked("/console/projects/loja")).toBeNull();
  expect(environmentAsked("/console/projects/loja/uat/acme")).toBeNull();
  expect(environmentAsked("/console/projects/%E0%A4%A/uat")).toBeNull();
});

test("the header says what the project file says, the cost and the box", async () => {
  service(everything);
  open();
  expect(await screen.findByRole("heading", { name: en["environment.system"] })).toBeTruthy();
  expect(screen.getByRole("heading", { name: "uat", level: 1 })).toBeTruthy();
  expect(screen.getByText(text("environment.of", { project: "Loja do Bairro" }))).toBeTruthy();
  expect(value(en["environment.versions"])).toBe(text("environment.versions.promoted", { from: "dev" }));
  expect(value(en["environment.region"])).toBe("us-central1");
  expect(value(en["environment.access"])).toBe(en["environment.access.closed"]);
  expect(value(en["overview.column.database"])).toBe(en["overview.database.shared"]);
  expect(value(en["overview.column.address"])).toBe("loja-uat.aleogr.dev");
  expect(value(en["environment.alias"])).toBe(en["environment.alias.no"]);
  expect(value(en["overview.column.cost"])).toBe("R$4.25");
  expect(screen.getByRole("link", { name: "aleogr-uat-loja-c2d3" }).getAttribute("href")).toBe("https://cloud.example/box");
});

test("each resource shows its own status, with the vendor's word beside it", async () => {
  service(everything);
  open();
  await screen.findByRole("heading", { name: en["environment.system"] });
  const api = rowOf("loja-api").getAllByRole("cell");
  expect(api[0].textContent).toBe(en["resource.kind.service"]);
  expect(api[1].textContent).toBe(en["status.needs attention"] + text("environment.said", { said: "CONDITION_FAILED" }));
  expect(api[1].querySelector(".sign-attention")).toBeTruthy();
  expect(api[2].textContent).toBe(
    text("environment.detail.version", { version: "1.4.0", image: "registry.example/loja/api:1.4.0" }) +
      text("environment.detail.region", { value: "us-central1" }) + text("environment.detail.address", { value: "https://loja-api.example" }),
  );
  expect(rowOf("loja-api-migrate").getAllByRole("cell")[1].querySelector(".sign-fine")).toBeTruthy();
  // The database is of the whole environment, and it is stopped: a hollow circle.
  // (The first row of the whole environment is its address.)
  // (Then comes the database of the environment, in the shared instance.)
  const database = part(en["environment.whole"]).getAllByRole("row")[3];
  // The name of a resource leads to its own screen, under this environment.
  expect(within(database).getByRole("link", { name: "loja-uat" }).getAttribute("href")).toBe(
    "/console/projects/loja/uat/resource?box=aleogr-uat-loja-c2d3&id=loja-uat",
  );
  const cells = within(database).getAllByRole("cell");
  expect(cells[0].textContent).toBe(en["resource.kind.database instance"] + "Cloud SQL instance");
  expect(cells[1].textContent).toContain(en["status.stopped"]);
  expect(cells[1].querySelector(".sign-absent")).toBeTruthy();
  expect(cells[2].textContent).toBe(en["environment.detail.off"]);
  // A status the console does not know is not known, with no sign; a job says its runs.
  const cleanup = rowOf("loja-cleanup").getAllByRole("cell");
  expect(cleanup[1].textContent).toBe(en["status.unknown"]);
  expect(cleanup[1].querySelector(".sign")).toBeNull();
  expect(cleanup[2].textContent).toContain(text("environment.detail.schedule", { value: "0 3 * * * UTC" }));
  expect(cleanup[2].textContent).toContain(text("environment.detail.lastResult", { value: "succeeded" }));
});

test("a static site is called what the project file calls it, not a service", async () => {
  const withSite = { ...file, components: [{ name: "help", kind: "static", address: "path" }] };
  const site = { ...uat, components: [{ name: "help", resources: [resource("loja-help", "service", "fine", { vendorKind: "Cloud Run service" })] }] };
  service({
    ...everything,
    [PROJECTS_API]: { body: { ...projects, projects: [{ ...projects.projects[0], file: { ...projects.projects[0].file, content: withSite } }] } },
    [CLOUD_API]: { body: { ...cloud, projects: [{ name: "loja", environments: [site] }] } },
  });
  open();
  const row = (await screen.findByRole("link", { name: "loja-help" })).closest("tr")!;
  expect(within(row).getAllByRole("cell")[0].textContent).toBe(en["resource.kind.static site"] + "Cloud Run service");
});

test("an environment in the cloud can be initialized again, quietly", async () => {
  service(everything);
  open();
  await screen.findByRole("heading", { name: en["environment.system"] });
  expect(screen.getByText(en["environment.initialize.again"], { exact: false })).toBeTruthy();
  expect(screen.getByRole("link", { name: en["environment.initialize.again.link"] }).getAttribute("href")).toMatch(/\/initialize$/);
  expect(screen.queryByText(en["environment.initialize.about"])).toBeNull();
});

test("the status of the system counts its resources and leaves the tenants out", async () => {
  service(everything);
  open();
  await screen.findByRole("heading", { name: en["environment.system"] });
  // Four of the system: one fails, one is fine, one stopped, one not known.
  expect(part(en["environment.system"]).getByText(text("status.summary.attention", { attention: 1, total: 4 }))).toBeTruthy();
  expect(part(en["environment.system"]).getByText(text("status.summary.alsoUnknown", { unknown: 1 }))).toBeTruthy();
});

test("tenants are apart: one row each, and what is dedicated to one has its own status", async () => {
  service(everything);
  open();
  await screen.findByRole("heading", { name: en["environment.system"] });
  const tenants = part(en["overview.column.tenants"]);
  const rows = tenants.getAllByRole("row");
  const cells = (row: HTMLElement) => within(row).getAllByRole("cell").map((c) => c.textContent);
  expect(within(rows[1]).getByRole("rowheader").textContent).toBe("acme");
  expect(cells(rows[1])).toEqual([
    "acme-loja-uat.aleogr.dev",
    text("environment.model", { services: "shared", database: "shared" }),
    text("status.summary.fine", { fine: 1, total: 1 }),
  ]);
  expect(cells(rows[2])).toEqual([
    "bazar-loja-uat.aleogr.dev",
    text("environment.model", { services: "shared", database: "shared" }),
    en["environment.tenant.shares"] + en["environment.tenant.noAddress"],
  ]);
  expect(tenants.getByRole("heading", { name: text("environment.tenant.only", { name: "acme" }) })).toBeTruthy();
  expect(tenants.getByRole("link", { name: "loja-acme-api" })).toBeTruthy();
  // It is not among the components.
  expect(part(en["environment.components"]).queryByText("loja-acme-api")).toBeNull();
});

test("what needs attention is only of this environment", async () => {
  service(everything);
  open();
  await screen.findByRole("heading", { name: en["environment.system"] });
  expect(part(en["overview.attention"]).getAllByRole("listitem").map((l) => l.textContent)).toEqual([
    text("environment.attention.resource", { name: "loja-api", said: "CONDITION_FAILED" }),
    text("environment.attention.notRead", { what: "Secret Manager secrets", why: "not allowed" }),
  ]);
});

test("what asks for no action is said under the system, not as something that needs attention", async () => {
  const quiet = {
    ...uat,
    components: [],
    notRead: [
      { what: "Cloud SQL instances", kind: "turned off", why: "a long message" },
      { what: "Cloud Run jobs", kind: "some regions", why: "northamerica-south1" },
      { what: "Secret Manager secrets", kind: "not asked", why: "listing them takes the full access" },
    ],
  };
  service({ ...everything, [CLOUD_API]: { body: { ...cloud, projects: [{ name: "loja", environments: [quiet] }] } } });
  open();
  await screen.findByRole("heading", { name: en["environment.system"] });
  expect(screen.queryByRole("heading", { name: en["overview.attention"] })).toBeNull();
  const system = part(en["environment.system"]);
  expect(system.getByText(text("environment.attention.turnedOff", { what: "Cloud SQL instances" }))).toBeTruthy();
  expect(system.getByText(text("environment.attention.someRegions", { what: "Cloud Run jobs", regions: "northamerica-south1" }))).toBeTruthy();
  expect(system.getByText(text("environment.attention.notAsked", { what: "Secret Manager secrets", why: "listing them takes the full access" }))).toBeTruthy();
});

test("what was made outside, in the box, is shown apart and marked", async () => {
  service(everything);
  open();
  await screen.findByRole("heading", { name: en["environment.system"] });
  const outside = part(en["environment.notManaged"]);
  expect(outside.getByText(en["environment.notManaged.about"])).toBeTruthy();
  expect(within(outside.getAllByRole("row")[1]).getAllByRole("cell")[0].textContent).toBe(en["resource.kind.other"] + "Pub/Sub topic");
});

test("an environment that is not in the cloud shows what the file says and why there is no status", async () => {
  service(everything);
  open("prd");
  expect(await screen.findByText(en["environment.absent"])).toBeTruthy();
  // "Initialize" is here, once, with what it creates.
  // It receives by promotion: nothing is promised for the automation.
  expect(screen.getByText(en["environment.initialize.about.promoted"].replace("{from}", "uat"))).toBeTruthy();
  expect(screen.getByRole("link", { name: en["environment.initialize"] }).getAttribute("href")).toBe("/console/projects/loja/prd/initialize");
  expect(value(en["environment.versions"])).toBe(text("environment.versions.promoted.confirm", { from: "uat" }));
  expect(value(en["overview.column.address"])).toBe("loja.com.br");
  // Nobody outside enters yet, whatever the file wants.
  expect(value(en["environment.access"])).toBe(en["environment.access.launching"]);
  expect(value(en["environment.alias"])).toBe(text("environment.alias.yes", { address: "loja.aleogr.dev" }));
  expect(value(en["overview.column.cost"])).toBe("R$0.00");
  expect(part(en["overview.attention"]).getByText(en["environment.attention.absent"])).toBeTruthy();
  expect(screen.queryByRole("heading", { name: en["environment.system"] })).toBeNull();
  expect(screen.queryByRole("heading", { name: en["environment.components"] })).toBeNull();
  // On its own domain a tenant is a subdomain.
  const acme = within(part(en["overview.column.tenants"]).getAllByRole("row")[1]).getAllByRole("cell");
  expect(acme.map((c) => c.textContent)).toEqual(["acme.loja.com.br", text("environment.model", { services: "shared", database: "shared" }), en["overview.status.absent"]]);
});

test("an environment only the cloud has says so", async () => {
  service({ ...everything, [CLOUD_API]: { body: { projects: [{ name: "loja", environments: [{ ...uat, name: "old", tenants: [] }] }] } } });
  open("old");
  await screen.findByRole("heading", { name: en["environment.system"] });
  expect(part(en["overview.attention"]).getByText(en["environment.attention.notInFile"])).toBeTruthy();
  expect(screen.queryByText(en["environment.versions"])).toBeNull();
  expect(screen.queryByRole("heading", { name: en["overview.column.tenants"] })).toBeNull();
});

test("a name that is nowhere says so", async () => {
  service(everything);
  open("nope");
  expect(await screen.findByText(en["environment.none"])).toBeTruthy();
  expect(screen.queryByRole("heading", { level: 2 })).toBeNull();
});

test("without the cloud the file still shows, and nothing is said to be missing", async () => {
  service({ ...everything, [CLOUD_API]: { status: 409, body: { error: "not connected" } } });
  open();
  const said = await screen.findByRole("alert");
  expect(said.textContent).toContain(en["environment.unread.cloud"]);
  expect(said.textContent).toContain(text("overview.unread.not connected", { vendor: "Google Cloud" }));
  expect(within(said).getByRole("link", { name: en["frame.warning.link"] }).getAttribute("href")).toBe(CONNECTIONS_PATH);
  expect(value(en["environment.region"])).toBe("us-central1");
  expect(screen.queryByText(en["environment.attention.absent"])).toBeNull();
  expect(screen.queryByText(en["environment.absent"])).toBeNull();
  expect(within(part(en["overview.column.tenants"]).getAllByRole("row")[1]).getAllByRole("cell")[2].textContent).toBe(en["overview.status.unread"]);
});

test("without GitHub the cloud still shows", async () => {
  service({ ...everything, [PROJECTS_API]: { status: 409, body: { error: "expired" } } });
  open();
  const said = await screen.findByRole("alert");
  expect(said.textContent).toContain(en["environment.unread.file"]);
  expect(said.textContent).toContain(text("overview.unread.expired", { vendor: "GitHub" }));
  expect(screen.getByRole("link", { name: "loja-api" })).toBeTruthy();
  expect(screen.queryByText(en["environment.attention.notInFile"])).toBeNull();
});

test("the summary of statuses: one failure wins, stopped beside running is normal", () => {
  const of = (...statuses: string[]) => summarized(counted(statuses.map((status) => ({ status }))));
  expect(of()).toEqual({ sign: null, key: "empty", unknown: 0 });
  expect(of("fine", "fine")).toEqual({ sign: "fine", key: "fine", unknown: 0 });
  expect(of("fine", "stopped")).toEqual({ sign: "fine", key: "fine", unknown: 0 });
  expect(of("fine", "stopped", "needs attention", "odd")).toEqual({ sign: "attention", key: "attention", unknown: 1 });
  expect(of("stopped", "absent")).toEqual({ sign: "absent", key: "stopped", unknown: 0 });
  expect(of("unknown", "")).toEqual({ sign: null, key: "unknown", unknown: 0 });
  expect(counted([{ status: "stopped" }, { status: "absent" }, {}])).toEqual({ total: 3, fine: 0, attention: 0, stopped: 2, unknown: 1 });
});

test("the shared platform is not an environment of a project", async () => {
  service({ ...everything, [CLOUD_API]: { body: { projects: [{ name: "shared", environments: [{ ...uat, name: "uat" }] }] } } });
  open("uat", "shared");
  expect(await screen.findByText(en["environment.none"])).toBeTruthy();
});

test("the version shows for the environment, for each component and for each program", async () => {
  service(everything);
  open();
  await screen.findByRole("heading", { name: en["environment.system"] });
  // The service of api runs 1.4.0 and its job 1.3.2: it is mixed.
  expect(value(en["overview.column.version"])).toBe(text("version.mixed", { count: 2 }));
  const block = (name: string) => within(screen.getByRole("heading", { name, level: 3 }).closest("details")!);
  expect(block("api").getByText(text("version.of", { version: text("version.mixed", { count: 2 }) }))).toBeTruthy();
  expect(block("cleanup").getByText(text("version.of", { version: en["version.none"] }))).toBeTruthy();
  // The resource tells the version and the whole name of the image.
  expect(rowOf("loja-api").getByText(text("environment.detail.version", { version: "1.4.0", image: "registry.example/loja/api:1.4.0" }))).toBeTruthy();
  // The database runs no program: it tells no version.
  expect(rowOf("loja-uat").queryByText(/Version/)).toBeNull();
});

test("a component lists its variables and secrets by name, never a value", async () => {
  service(everything);
  open();
  await screen.findByRole("heading", { name: en["environment.system"] });
  const named = within(screen.getByRole("group", { name: text("environment.variables.of", { name: "api" }) }));
  const cells = (name: string) =>
    within(named.getByRole("rowheader", { name }).closest("tr")!)
      .getAllByRole("cell")
      .map((c) => c.textContent);
  expect(cells("PUBLIC_URL")).toEqual([en["resource.variable"], en["resource.neverShown"], "loja-api"]);
  expect(cells("DB_PASSWORD")).toEqual([en["resource.kind.secret"], en["resource.neverShown"], "loja-api"]);
  // A component with neither has no such table.
  expect(screen.queryByRole("group", { name: text("environment.variables.of", { name: "cleanup" }) })).toBeNull();
});

const theDoor = { address: "loja-uat.aleogr.dev", name: "aleogr-uat-loja", project: "loja", environment: "uat", closed: true };

test("the address is a link once its door stands, and a row of the whole environment says it is closed", async () => {
  const list = { guests: [{ email: "ana@example.com" }], others: 0, signIns: true, used: 0, seats: 50 };
  service({ ...everything, [DOORS_API]: { body: { doors: [theDoor] } }, [guestsApi("loja", "uat")]: { body: list } });
  open();
  expect(await screen.findByText("ana@example.com")).toBeTruthy();
  const inHeader = screen.getByText(en["overview.column.address"], { selector: "dt" }).nextElementSibling!.querySelector("a")!;
  expect(inHeader.getAttribute("href")).toBe("https://loja-uat.aleogr.dev");
  const row = part(en["environment.whole"]).getAllByRole("row")[1];
  expect(within(row).getByRole("link", { name: "loja-uat.aleogr.dev" }).getAttribute("href")).toBe("https://loja-uat.aleogr.dev");
  const cells = within(row).getAllByRole("cell");
  expect(cells[0].textContent).toContain(en["environment.address.vendorKind"]);
  expect(cells[1].textContent).toBe(en["status.fine"]);
  expect(cells[1].querySelector(".sign-fine")).toBeTruthy();
  expect(cells[2].textContent).toContain(text("environment.address.door", { name: "aleogr-uat-loja" }));
  expect(cells[2].textContent).toContain(en["environment.address.closed"]);
  expect(screen.queryByText(text("environment.attention.open", { address: "loja-uat.aleogr.dev" }))).toBeNull();
});

test("an address that is not made yet says so, and is no link", async () => {
  // A door of another environment is not this one's.
  service({ ...everything, [DOORS_API]: { body: { doors: [{ ...theDoor, environment: "dev", address: "loja-dev.aleogr.dev" }] } } });
  open();
  await screen.findByRole("heading", { name: en["environment.system"] });
  expect(value(en["overview.column.address"])).toBe("loja-uat.aleogr.dev");
  expect(screen.queryByRole("link", { name: "loja-uat.aleogr.dev" })).toBeNull();
  const cells = within(part(en["environment.whole"]).getAllByRole("row")[1]).getAllByRole("cell");
  expect(cells[1].textContent).toBe(en["status.absent"]);
  expect(cells[2].textContent).toBe(en["environment.address.absent"]);
  // No list to show guests of.
  expect(screen.queryByRole("heading", { name: en.guests })).toBeNull();
});

test("a door without a guest list, in an environment the file closes, asks for attention", async () => {
  service({ ...everything, [DOORS_API]: { body: { doors: [{ ...theDoor, closed: false }] } } });
  open();
  await screen.findByRole("heading", { name: en["environment.system"] });
  expect(part(en["overview.attention"]).getByText(text("environment.attention.open", { address: "loja-uat.aleogr.dev" }))).toBeTruthy();
  const cells = within(part(en["environment.whole"]).getAllByRole("row")[1]).getAllByRole("cell");
  expect(cells[1].querySelector(".sign-attention")).toBeTruthy();
  expect(cells[2].textContent).toContain(en["environment.address.open"]);
});

test("when the doors were not read, the address stays as the file tells it and the row says why", async () => {
  service({ ...everything, [DOORS_API]: { status: 409, body: { error: "not connected" } } });
  open();
  await screen.findByRole("heading", { name: en["environment.system"] });
  expect(screen.queryByRole("link", { name: "loja-uat.aleogr.dev" })).toBeNull();
  const cells = within(part(en["environment.whole"]).getAllByRole("row")[1]).getAllByRole("cell");
  expect(cells[1].textContent).toBe(en["status.unknown"]);
  expect(cells[2].textContent).toContain(en["environment.address.unread"]);
});

const onItsDomain = { address: "loja.com.br", name: "aleogr-prd-loja", project: "loja", environment: "prd", closed: true, own: true };
const withPrd = (doors: unknown[]) => ({
  ...everything,
  [CLOUD_API]: { body: { projects: [{ name: "loja", environments: [{ ...uat, name: "prd" }] }] } },
  [DOORS_API]: { body: { doors } },
  [guestsApi("loja", "prd")]: { body: { guests: [{ email: "ana@example.com" }], others: 0, signIns: true, used: 0, seats: 50 } },
});

test("an own domain with no door yet says that the launch makes it", async () => {
  service(withPrd([]));
  open("prd");
  await screen.findByRole("heading", { name: en["environment.system"] });
  const cells = within(part(en["environment.whole"]).getAllByRole("row")[1]).getAllByRole("cell");
  expect(cells[1].textContent).toBe(en["status.absent"]);
  expect(cells[2].textContent).toBe(en["environment.address.absent.own"]);
});

test("an own domain with its door is a link, closed for now, with its guest list", async () => {
  service(withPrd([onItsDomain]));
  open("prd");
  expect(await screen.findByText("ana@example.com")).toBeTruthy();
  const inHeader = screen.getByText(en["overview.column.address"], { selector: "dt" }).nextElementSibling!.querySelector("a")!;
  expect(inHeader.getAttribute("href")).toBe("https://loja.com.br");
  expect(value(en["environment.access"])).toBe(en["environment.access.launching"]);
  const cells = within(part(en["environment.whole"]).getAllByRole("row")[1]).getAllByRole("cell");
  expect(cells[1].querySelector(".sign-fine")).toBeTruthy();
  expect(cells[2].textContent).toContain(en["environment.address.closed"]);
});

test("open to anyone, it says so, has Close beside it and keeps its guest list", async () => {
  const away = { address: "loja.aleogr.dev", name: "aleogr-prd-loja", project: "loja", environment: "prd", closed: false, to: "loja.com.br" };
  service(withPrd([{ ...onItsDomain, closed: false }, away]));
  open("prd");
  expect((await screen.findByRole("link", { name: text("close.title", { name: "prd" }) })).getAttribute("href")).toBe("/console/projects/loja/prd/close");
  expect(value(en["environment.access"])).toBe(en["environment.access.open"]);
  expect(value(en["environment.alias"])).toContain(text("environment.alias.away", { domain: "loja.com.br" }));
  expect(screen.getByText(text("guests.kept", { domain: "loja.com.br", name: "prd" }))).toBeTruthy();
  expect(screen.queryByText("ana@example.com")).toBeNull();
  expect(screen.queryByText(text("environment.attention.open", { address: "loja.com.br" }))).toBeNull();
});

test("out of the file, an own domain that still answers goes on showing", async () => {
  service({ ...withPrd([{ ...onItsDomain, environment: "old", name: "aleogr-old-loja" }]), [CLOUD_API]: { body: { projects: [{ name: "loja", environments: [{ ...uat, name: "old" }] }] } }, [guestsApi("loja", "old")]: { body: { guests: [], others: 0, signIns: true, used: 0, seats: 50 } } });
  open("old");
  await screen.findByRole("heading", { name: en["environment.system"] });
  expect(part(en["environment.whole"]).getByRole("link", { name: "loja.com.br" })).toBeTruthy();
});

// The database of an environment lives in the shared instance, in the box
// of the platform.
const platformWith = (fields: Record<string, unknown>, status = "fine") => ({
  projects: [
    { name: "loja", environments: [uat] },
    {
      name: "shared",
      environments: [{ name: "shared", box: { id: "aleogr-shared-k7m2", link: "" }, shared: [resource("aleogr-shared-us-central1", "database instance", status, { fields })] }],
    },
  ],
  mislabelled: [],
  notManaged: [],
});

test("with the shared instance on, the database is shown with who signs in to it", async () => {
  service({
    ...everything,
    [CLOUD_API]: {
      body: platformWith({
        on: true,
        databases: ["loja_uat_c2d3", "padaria_dev_x1y2"],
        databaseUsers: ["loja-api@aleogr-uat-loja-c2d3.iam", "loja-cleanup@aleogr-uat-loja-c2d3.iam", "padaria-web@aleogr-dev-padaria-x1y2.iam"],
      }),
    },
  });
  open();
  await screen.findByRole("heading", { name: en["environment.system"] });
  const cells = rowOf("loja_uat_c2d3").getAllByRole("cell");
  expect(cells[0].textContent).toBe(en["overview.column.database"] + en["environment.database.vendorKind"]);
  expect(cells[1].textContent).toBe(en["status.fine"]);
  expect(cells[1].querySelector(".sign-fine")).toBeTruthy();
  expect(cells[2].textContent).toContain(text("environment.database.users", { names: "api, cleanup" }));
  expect(within(cells[2]).getByRole("link", { name: "aleogr-shared-us-central1" }).getAttribute("href")).toBe("/console/platform");
});

test("with the shared instance stopped, the database says it was not read", async () => {
  service({ ...everything, [CLOUD_API]: { body: platformWith({ on: false }, "stopped") } });
  open();
  await screen.findByRole("heading", { name: en["environment.system"] });
  const cells = rowOf("loja_uat_c2d3").getAllByRole("cell");
  expect(cells[1].textContent).toBe(en["status.stopped"]);
  expect(cells[2].textContent).toContain(en["environment.database.stopped"]);
});

test("a database that is not in the instance is absent, and says how it is made", async () => {
  service({ ...everything, [CLOUD_API]: { body: platformWith({ on: true, databases: [], databaseUsers: [] }) } });
  open();
  await screen.findByRole("heading", { name: en["environment.system"] });
  const cells = rowOf("loja_uat_c2d3").getAllByRole("cell");
  expect(cells[1].textContent).toBe(en["status.absent"]);
  expect(cells[2].textContent).toContain(en["environment.database.absent"]);
});

test("an environment with no shared database shows no database row", async () => {
  service(everything);
  open("prd");
  await screen.findByRole("heading", { level: 1 });
  expect(screen.queryByText(en["environment.database.vendorKind"])).toBeNull();
});

const theAlias = { ...theDoor, address: "loja.aleogr.dev" };
const markedFor = (name: string) => ({
  body: {
    ...projects,
    projects: projects.projects.map((p) => ({
      ...p,
      file: { ...p.file, content: { ...file, environments: file.environments.map((e) => ({ ...e, alias: e.name === name })) } },
    })),
  },
});

test("the clean alias shows where it stands, with a link, and as not made while it is not", async () => {
  const guests = { [guestsApi("loja", "uat")]: { body: { guests: [], others: 0, signIns: true, used: 0, seats: 50 } } };
  service({ ...everything, ...guests, [PROJECTS_API]: markedFor("uat"), [DOORS_API]: { body: { doors: [theDoor, theAlias] } } });
  open();
  await screen.findByRole("heading", { name: en["environment.system"] });
  const links = screen.getAllByRole("link", { name: "loja.aleogr.dev" });
  expect(links.map((l) => l.getAttribute("href"))).toEqual(["https://loja.aleogr.dev", "https://loja.aleogr.dev"]);
  expect(rowOf("loja.aleogr.dev").getByText(en["status.fine"])).toBeTruthy();
  expect(rowOf("loja.aleogr.dev").getByText(en["environment.address.closed"])).toBeTruthy();
  cleanup();
  service({ ...everything, ...guests, [PROJECTS_API]: markedFor("uat"), [DOORS_API]: { body: { doors: [theDoor] } } });
  open();
  await screen.findByRole("heading", { name: en["environment.system"] });
  expect(value(en["environment.alias"])).toBe(text("environment.alias.absent", { address: "loja.aleogr.dev" }));
  expect(rowOf("loja.aleogr.dev").getByText(en["environment.alias.make"])).toBeTruthy();
  cleanup();
  // It opens another: nothing of it is here.
  service({ ...everything, ...guests, [PROJECTS_API]: markedFor("dev"), [DOORS_API]: { body: { doors: [theDoor, { ...theAlias, environment: "dev", name: "aleogr-dev-loja" }] } } });
  open();
  await screen.findByRole("heading", { name: en["environment.system"] });
  expect(value(en["environment.alias"])).toBe(en["environment.alias.no"]);
  expect(screen.queryByRole("rowheader", { name: "loja.aleogr.dev" })).toBeNull();
});
