import { afterEach, expect, test, vi } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { CONNECTIONS_PATH } from "./Connections";
import { Resource, resourceAsked, resourcePath, shortName } from "./Resource";
import { HIDDEN, flattened } from "./readings";

afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) =>
  en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));

const BOX = "aleogr-uat-loja-c2d3";
const API = `/api/cloud/boxes/${BOX}/resources`;
const id = (name: string) => `projects/${BOX}/locations/us-central1/services/${name}`;
// A service as the service answers it: the values of variables and what
// is named as a secret already taken out.
const api = {
  id: id("loja-api"),
  link: "https://cloud.example/loja-api",
  kind: "service",
  vendorKind: "Cloud Run service",
  name: "loja-api",
  region: "us-central1",
  status: "needs attention",
  said: "CONDITION_FAILED",
  managed: true,
  labels: { "aleogr-managed": "true", "aleogr-project": "loja", "aleogr-environment": "uat", "aleogr-component": "api", "aleogr-version": "9f8e7d6", team: "store" },
  fields: {
    version: "registry.example/loja/api:1.4.0",
    addresses: ["https://loja-api.example", "https://loja-api-2.example"],
    access: "not read",
    ingress: "INGRESS_TRAFFIC_ALL",
    lastDeployment: "2026-01-14T12:00:00Z",
    variables: ["PUBLIC_URL"],
    secrets: [{ name: "DB_PASSWORD", secret: "loja-db" }],
    versionName: "9f8e7d6",
    somethingNew: 7,
  },
  properties: {
    name: id("loja-api"),
    generation: "28",
    template: {
      containers: [
        {
          image: "registry.example/loja/api:1.4.0",
          env: [
            { name: "PUBLIC_URL", value: HIDDEN },
            { name: "DB_PASSWORD", valueSource: { secretKeyRef: { secret: "loja-db", version: "latest" } } },
          ],
        },
      ],
      scaling: {},
    },
    urls: [],
  },
};
const database = {
  id: "projects/x/instances/loja-uat",
  kind: "database instance",
  name: "loja-uat",
  status: "stopped",
  said: "STOPPED",
  managed: false,
  labels: {},
  fields: { engine: "POSTGRES_16", on: false, size: "db-f1-micro" },
  properties: { settings: { rootPassword: HIDDEN } },
};
const queue = { id: "queue", kind: "other", vendorKind: "Pub/Sub topic", name: "queue", status: "weird", managed: false, labels: {}, fields: {}, properties: {} };

type Said = { status?: number; body?: unknown };
function service(said: Said = { body: { resources: [api, database, queue], notRead: [] } }) {
  const calls: string[] = [];
  vi.stubGlobal("fetch", (url: string) => {
    calls.push(url);
    const { status = 200, body = {} } = url === API ? said : {};
    return Promise.resolve({ ok: status === 200, status, json: () => Promise.resolve(body) });
  });
  return calls;
}
function open(which = api.id) {
  render(
    <I18nProvider>
      <Resource box={BOX} id={which} />
    </I18nProvider>,
  );
}
const part = (name: string) => within(screen.getByRole("region", { name }));
const cells = (p: ReturnType<typeof within>, name: string) =>
  within(p.getByRole("rowheader", { name }).closest("tr")!)
    .getAllByRole("cell")
    .map((c) => c.textContent);
// One explained field of the list: its value and, when it has one, its sentence.
const field = (p: ReturnType<typeof within>, name: string) =>
  [...p.getByText(name, { selector: "dt" }).parentElement!.querySelectorAll("dd")].map((d) => d.textContent);
const value = (name: string) => screen.getByText(name, { selector: "dt" }).nextElementSibling!;

test("the address of a resource says where it sits and which it is", () => {
  const under = resourcePath({ project: "loja", environment: "uat" }, BOX, api.id);
  expect(under).toBe(`/console/projects/loja/uat/resource?box=${BOX}&id=${encodeURIComponent(api.id)}`);
  const [path, search] = under.split("?");
  expect(resourceAsked(path, `?${search}`)).toEqual({ place: { project: "loja", environment: "uat" }, box: BOX, id: api.id });
  const loose = resourcePath(null, "by-hand", "a/b");
  expect(loose).toBe("/console/not-managed/resource?box=by-hand&id=a%2Fb");
  expect(resourceAsked("/console/not-managed/resource", "?box=by-hand&id=a%2Fb")).toEqual({ place: null, box: "by-hand", id: "a/b" });
  // Without the box or the name, or anywhere else, it is not a resource.
  expect(resourceAsked("/console/not-managed/resource", "?box=by-hand")).toBeNull();
  expect(resourceAsked("/console/projects/loja/uat/resource", "")).toBeNull();
  expect(resourceAsked("/console/projects/loja/resource", "?box=a&id=b")).toBeNull();
  expect(resourceAsked("/console/costs", "?box=a&id=b")).toBeNull();
  expect(shortName(api.id)).toBe("loja-api");
});

test("everything inside what the vendor returned becomes a pair of path and value", () => {
  expect(flattened(api.properties)).toEqual([
    ["name", api.id],
    ["generation", "28"],
    ["template.containers[0].image", "registry.example/loja/api:1.4.0"],
    ["template.containers[0].env[0].name", "PUBLIC_URL"],
    ["template.containers[0].env[0].value", HIDDEN],
    ["template.containers[0].env[1].name", "DB_PASSWORD"],
    ["template.containers[0].env[1].valueSource.secretKeyRef.secret", "loja-db"],
    ["template.containers[0].env[1].valueSource.secretKeyRef.version", "latest"],
    ["template.scaling", "{}"],
    ["urls", "[]"],
  ]);
  expect(flattened({ a: true, b: null, c: 0 })).toEqual([
    ["a", "true"],
    ["b", "null"],
    ["c", "0"],
  ]);
  expect(flattened(undefined)).toEqual([["", ""]]);
});

test("the header says the name, the kind, the status, whom it serves and the mark of the console", async () => {
  const calls = service();
  open();
  expect(await screen.findByRole("heading", { name: "loja-api", level: 1 })).toBeTruthy();
  expect(calls).toEqual([API]);
  expect(screen.getByText(`${en["resource.kind.service"]} (Cloud Run service)`)).toBeTruthy();
  expect(screen.getByText(en["resource.managed"])).toBeTruthy();
  const status = value(en["environment.column.status"]);
  expect(status.textContent).toBe(en["status.needs attention"] + text("environment.said", { said: "CONDITION_FAILED" }));
  expect(status.querySelector(".sign-attention")).toBeTruthy();
  expect(Array.from(value(en["resource.serves"]).children).map((c) => c.textContent)).toEqual([
    text("resource.serves.component", { name: "api" }),
    text("resource.serves.environment", { name: "uat" }),
    text("resource.serves.project", { name: "loja" }),
  ]);
  expect(value(en["environment.box"]).textContent).toBe(BOX);
  expect(screen.getByRole("link", { name: en["resource.vendor.open"] }).getAttribute("href")).toBe("https://cloud.example/loja-api");
});

test("the fields the console chose are explained, each in one sentence", async () => {
  service();
  open();
  await screen.findByRole("heading", { name: "loja-api", level: 1 });
  const fields = part(en["resource.fields"]);
  expect(fields.getAllByRole("term").map((h) => h.textContent)).toEqual([
    en["environment.region"],
    en["resource.field.version"],
    en["resource.field.versionName"],
    en["resource.field.addresses"],
    en["resource.field.access"],
    en["resource.field.ingress"],
    en["resource.field.lastDeployment"],
    "somethingNew",
  ]);
  expect(field(fields, en["resource.field.version"])).toEqual(["1.4.0 (registry.example/loja/api:1.4.0)", en["resource.field.version.about"]]);
  expect(field(fields, en["resource.field.addresses"])[0]).toBe("https://loja-api.example, https://loja-api-2.example");
  expect(field(fields, en["resource.field.lastDeployment"])[0]).toMatch(/^Jan 14, 2026/);
  // A field the console does not explain yet shows by its own name.
  expect(field(fields, "somethingNew")).toEqual(["7"]);
  // They are a list, and no table: a long value takes the whole width.
  expect(fields.queryByRole("table")).toBeNull();
  expect(fields.getByText("7").closest("dl")?.className).toBe("resource-fields");
});

test("variables and secrets show by name, and a value never", async () => {
  service();
  open();
  await screen.findByRole("heading", { name: "loja-api", level: 1 });
  const named = part(en["resource.variables"]);
  expect(cells(named, "PUBLIC_URL")).toEqual([en["resource.variable"], en["resource.neverShown"]]);
  expect(cells(named, "DB_PASSWORD")).toEqual([en["resource.kind.secret"], en["resource.neverShown"] + text("resource.secret.keptIn", { secret: "loja-db" })]);
});

test("where the service took a value out, the screen says so, in the table and in the text as returned", async () => {
  service();
  open();
  await screen.findByRole("heading", { name: "loja-api", level: 1 });
  const all = part(en["resource.all"]);
  expect(cells(all, "template.containers[0].env[0].value")).toEqual([en["resource.neverShown"]]);
  const returned = all.getByText(en["resource.returned"]).closest("details")!.querySelector("pre")!.textContent!;
  expect(JSON.parse(returned).template.containers[0].env[0]).toEqual({ name: "PUBLIC_URL", value: en["resource.neverShown"] });
  // The word the service leaves is never what the operator reads.
  expect(document.body.textContent).not.toContain(HIDDEN);
});

test("every label shows, the ones of the console with their meaning", async () => {
  service();
  open();
  await screen.findByRole("heading", { name: "loja-api", level: 1 });
  const labels = part(en["resource.labels"]);
  expect(labels.getAllByRole("rowheader").map((h) => h.textContent)).toEqual(["aleogr-component", "aleogr-environment", "aleogr-managed", "aleogr-project", "aleogr-version", "team"]);
  expect(cells(labels, "aleogr-component")).toEqual(["api", en["resource.label.aleogr-component"]]);
  expect(cells(labels, "team")).toEqual(["store", en["resource.label.other"]]);
});

test("all other properties start folded, say how many they are and can be filtered", async () => {
  service();
  open();
  await screen.findByRole("heading", { name: "loja-api", level: 1 });
  const all = part(en["resource.all"]);
  const fold = all.getByText(text("resource.all.count", { count: 10 })).closest("details")!;
  expect(fold.open).toBe(false);
  expect(within(fold).getAllByRole("rowheader")).toHaveLength(10);
  fireEvent.change(all.getByRole("searchbox", { name: en["resource.filter"] }), { target: { value: "ENV[1]" } });
  expect(within(fold).getAllByRole("rowheader").map((h) => h.textContent)).toEqual([
    "template.containers[0].env[1].name",
    "template.containers[0].env[1].valueSource.secretKeyRef.secret",
    "template.containers[0].env[1].valueSource.secretKeyRef.version",
  ]);
  expect(all.getByText(text("resource.filter.count", { count: 3, total: 10 }))).toBeTruthy();
  // The filter also looks at values, as they are written on the screen.
  fireEvent.change(all.getByRole("searchbox"), { target: { value: "never shown" } });
  expect(within(fold).getAllByRole("rowheader").map((h) => h.textContent)).toEqual(["template.containers[0].env[0].value"]);
});

test("a resource that is not managed says so, and still shows what the console can explain", async () => {
  service();
  open(database.id);
  expect(await screen.findByRole("heading", { name: "loja-uat", level: 1 })).toBeTruthy();
  expect(screen.getByText(en["resource.notManaged"])).toBeTruthy();
  expect(value(en["resource.serves"]).textContent).toBe(en["resource.serves.none"]);
  expect(value(en["environment.column.status"]).querySelector(".sign-absent")).toBeTruthy();
  const fields = part(en["resource.fields"]);
  expect(field(fields, en["resource.field.on"])[0]).toBe(en["environment.detail.off"]);
  expect(field(fields, en["resource.field.engine"])[0]).toBe("POSTGRES_16");
  // A database is no program: it has no table of variables.
  expect(screen.queryByRole("region", { name: en["resource.variables"] })).toBeNull();
  expect(part(en["resource.labels"]).getByText(en["resource.labels.none"])).toBeTruthy();
  expect(cells(part(en["resource.all"]), "settings.rootPassword")).toEqual([en["resource.neverShown"]]);
  // It has no page at the vendor to lead to.
  expect(screen.queryByRole("link", { name: en["resource.vendor.open"] })).toBeNull();
});

test("a kind the console does not know shows as other, with a status not known and no field", async () => {
  service();
  open("queue");
  await screen.findByRole("heading", { name: "queue", level: 1 });
  expect(screen.getByText(`${en["resource.kind.other"]} (Pub/Sub topic)`)).toBeTruthy();
  expect(value(en["environment.column.status"]).textContent).toBe(en["status.unknown"]);
  expect(part(en["resource.fields"]).getByText(en["resource.fields.none"])).toBeTruthy();
  expect(part(en["resource.all"]).getByText(text("resource.all.count", { count: 0 }))).toBeTruthy();
});

test("a service with no variable and no secret says so", async () => {
  service({ body: { resources: [{ ...api, fields: { ...api.fields, variables: [], secrets: [] } }] } });
  open();
  await screen.findByRole("heading", { name: "loja-api", level: 1 });
  expect(part(en["resource.variables"]).getByText(en["resource.variables.none"])).toBeTruthy();
});

test("a resource that is not in its box says so, with what could not be read", async () => {
  service({ body: { resources: [database], notRead: [{ what: "Cloud Run services", kind: "refused", why: "not allowed" }] } });
  open();
  expect(await screen.findByText(en["resource.none"])).toBeTruthy();
  expect(screen.getByRole("heading", { name: "loja-api", level: 1 })).toBeTruthy();
  expect(screen.getByText(text("environment.attention.notRead", { what: "Cloud Run services", why: "not allowed" }))).toBeTruthy();
});

test("without the cloud the screen says why and leads to Connections", async () => {
  service({ status: 409, body: { error: "expired" } });
  open();
  const alert = await screen.findByRole("alert");
  expect(alert.textContent).toContain(text("overview.unread.expired", { vendor: en["connections.vendor.gcp"] }));
  expect(within(alert).getByRole("link").getAttribute("href")).toBe(CONNECTIONS_PATH);
});

test("two resources with the same name in different regions are told apart", async () => {
  const other = { ...api, id: api.id.replace("us-central1", "southamerica-east1"), region: "southamerica-east1" };
  service({ body: { resources: [api, other] } });
  open(other.id);
  await screen.findByRole("heading", { name: "loja-api", level: 1 });
  expect(field(part(en["resource.fields"]), en["environment.region"])[0]).toBe("southamerica-east1");
});

test("the version the console put there is explained, as a field and as a label", async () => {
  service();
  open();
  await screen.findByRole("region", { name: en["resource.fields"] });
  expect(field(part(en["resource.fields"]), en["resource.field.versionName"])).toEqual(["9f8e7d6", en["resource.field.versionName.about"]]);
  expect(cells(part(en["resource.labels"]), "aleogr-version")).toEqual(["9f8e7d6", en["resource.label.aleogr-version"]]);
});
