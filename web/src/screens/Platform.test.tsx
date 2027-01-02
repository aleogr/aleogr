import { afterEach, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { CONNECTIONS_PATH } from "./Connections";
import { COSTS_API, COSTS_PATH } from "./Costs";
import { CLOUD_API, PROJECTS_API } from "./Overview";
import { Platform } from "./Platform";
import { resourceAsked, resourcePath } from "./Resource";

afterEach(() => {
  vi.unstubAllGlobals();
  window.sessionStorage.clear();
});

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) =>
  en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));

const BOX = "aleogr-shared-k7m2";
const resource = (name: string, kind: string, status: string, more: Record<string, unknown> = {}) => ({ id: `id/${name}`, kind, name, status, managed: true, ...more });
const instance = (more: Record<string, unknown> = {}) =>
  resource("aleogr-shared-us-central1", "database instance", "fine", {
    region: "us-central1",
    said: "RUNNABLE",
    vendorKind: "Cloud SQL instance",
    fields: { engine: "POSTGRES_16", on: true, size: "db-f1-micro" },
    ...more,
  });
const platform = (shared: unknown[], more: Record<string, unknown> = {}) => ({
  name: "shared",
  environments: [{ name: "", box: { id: BOX, name: "shared", link: "https://cloud.example/shared" }, shared, components: [], tenants: [], notManaged: [], ...more }],
});
const shutdown = resource("aleogr-shared-stop", "scheduled job", "fine", { region: "us-central1", vendorKind: "Cloud Scheduler job", fields: { when: "0 22 * * 1-5", timeZone: "America/Sao_Paulo", lastResult: "succeeded" } });
const bucket = resource("aleogr-shared-backups", "storage bucket", "fine");
const cloudWith = (shared: unknown[], more: Record<string, unknown> = {}) => ({
  projects: [platform(shared, more), { name: "loja", environments: [{ name: "uat", box: { id: "b-uat" } }, { name: "prd", box: { id: "b-prd" } }] }],
  notManaged: [],
});
const environment = (name: string, region: string, database: unknown) => ({ name, region, access: "closed", address: { kind: "aleogr" }, database, tenants: [] });
const projects = {
  projects: [
    {
      repository: { name: "loja", owner: "example-org", link: "https://github.example/example-org/loja" },
      file: {
        found: true,
        valid: true,
        content: {
          name: "loja",
          environments: [
            environment("dev", "us-central1", { instance: "shared" }),
            environment("uat", "southamerica-east1", { instance: "shared" }),
            environment("prd", "us-central1", { instance: "own" }),
          ],
        },
      },
    },
  ],
};
// Credits taken off: what is shown is the net.
const money = (net: number) => [{ currency: "BRL", gross: net + 9000000, credits: 9000000, net }];
const costs = { able: true, platform: [{ box: BOX, costs: money(42500000) }, { box: "older", costs: money(1500000) }], projects: [] };

type Said = { status?: number; body?: unknown };
const everything = (cloud: unknown = cloudWith([instance(), shutdown, bucket])): Record<string, Said> => ({
  [CLOUD_API]: { body: cloud },
  [PROJECTS_API]: { body: projects },
  [COSTS_API]: { body: costs },
});
function service(said: Record<string, Said> = everything()) {
  vi.stubGlobal("fetch", (url: string) => {
    const { status = 200, body = {} } = said[url] ?? {};
    return Promise.resolve({ ok: status === 200, status, json: () => Promise.resolve(body) });
  });
}
const open = () =>
  render(
    <I18nProvider>
      <Platform />
    </I18nProvider>,
  );
const part = (name: string) => within(screen.getByRole("region", { name }));
const said = (p: ReturnType<typeof within> | typeof screen, name: string) => p.getByText(name, { selector: "dt" }).nextElementSibling!;
const cells = (p: ReturnType<typeof within>, n: number) =>
  within(p.getAllByRole("row")[n])
    .getAllByRole("cell")
    .map((c: HTMLElement) => c.textContent);
// The state in evidence: on or stopped, with the vendor's word.
const state = () => document.querySelector("#platform-instance + .platform-turn .platform-state")!.textContent;
const ready = () => screen.findByRole("heading", { name: en["platform.instance"] });

test("not created yet: the screen says when it comes, what it will hold and what it is not", async () => {
  service(everything({ projects: [{ name: "loja", environments: [] }], notManaged: [{ box: { id: "old" }, resources: [instance({ managed: false })] }] }));
  open();
  expect(await screen.findByText(en["overview.platform.none"])).toBeTruthy();
  const create = screen.getByRole("link", { name: new RegExp(en["platform.create"]) });
  expect(create.getAttribute("href")).toBe("/console/platform/create");
  expect(create.textContent).toContain(en["platform.create.hint"]);
  expect(screen.getByText(en["platform.none.holds"])).toBeTruthy();
  expect(screen.getByText(en["platform.none.notIt"], { exact: false })).toBeTruthy();
  expect(screen.getByRole("link", { name: en["platform.none.see"] }).getAttribute("href")).toBe("/console/not-managed");
  // An instance made outside the console is not the platform.
  expect(screen.queryByRole("heading", { name: en["platform.instance"] })).toBeNull();
  expect(screen.queryByText("aleogr-shared-us-central1")).toBeNull();
});

test("the header says the cloud, the box and the way to the vendor", async () => {
  service();
  open();
  await ready();
  expect(screen.getByRole("heading", { name: en["place.platform"], level: 1 })).toBeTruthy();
  expect(screen.getAllByText(en["platform.cloud"], { selector: "dt" })[0].nextElementSibling!.textContent).toBe(en["connections.vendor.gcp"]);
  expect(screen.getByText(en["environment.box"], { selector: "dt" }).nextElementSibling!.textContent).toBe(`shared (${BOX})`);
  expect(screen.getByRole("link", { name: en["notManaged.box.open"] }).getAttribute("href")).toBe("https://cloud.example/shared");
});

test("the instance on: the state in evidence, its properties and the cost of the whole platform", async () => {
  service();
  open();
  await ready();
  const it = part(en["platform.instance"]);
  expect(state()).toBe(en["platform.instance.on"] + text("environment.said", { said: "RUNNABLE" }));
  const name = it.getByRole("link", { name: "aleogr-shared-us-central1" });
  expect(name.getAttribute("href")).toBe(`/console/platform/resource?box=${BOX}&id=id%2Faleogr-shared-us-central1`);
  expect(said(it, en["environment.region"]).textContent).toBe("us-central1");
  expect(said(it, en["resource.field.size"]).textContent).toBe("db-f1-micro");
  expect(said(it, en["resource.field.engine"]).textContent).toBe("POSTGRES_16");
  // Every box of the platform, added: the cost is not split among projects.
  const cost = await it.findByRole("link", { name: /44\.00/ });
  expect(cost.getAttribute("href")).toBe(COSTS_PATH);
  expect(said(it, en["platform.cost"]).textContent).toContain(en["platform.cost.whole"]);
});

test("the instance stopped: said so, and who uses it shows offline, which is no error", async () => {
  service(everything(cloudWith([instance({ status: "stopped", said: "STOPPED", fields: { engine: "POSTGRES_16", on: false, size: "db-f1-micro" } })])));
  open();
  await ready();
  expect(state()).toBe(en["platform.instance.stopped"] + en["platform.instance.waits"] + " · " + text("environment.said", { said: "STOPPED" }));
  const users = part(en["platform.users"]);
  await users.findByRole("table");
  expect(cells(users, 2)[2]).toBe(en["platform.users.offline"]);
  expect(screen.queryByRole("alert")).toBeNull();
});

test("an instance the vendor says is turned off is stopped, whatever its status word", async () => {
  service(everything(cloudWith([instance({ fields: { on: false } })])));
  open();
  await ready();
  expect(state()).toBe(en["platform.instance.stopped"] + en["platform.instance.waits"] + " · " + text("environment.said", { said: "RUNNABLE" }));
});

test("an instance whose status is stopped is stopped, even when the vendor's switch was not read", async () => {
  service(everything(cloudWith([instance({ status: "stopped", said: "SUSPENDED", fields: { engine: "POSTGRES_16" } })])));
  open();
  await ready();
  expect(state()).toBe(en["platform.instance.stopped"] + en["platform.instance.waits"] + " · " + text("environment.said", { said: "SUSPENDED" }));
});

test("while the costs are being read the cost says so, and not that it was not read", async () => {
  const all = everything();
  vi.stubGlobal("fetch", (url: string) =>
    url === COSTS_API ? new Promise(() => {}) : Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve(all[url]?.body ?? {}) }),
  );
  open();
  await ready();
  expect(screen.getByRole("link", { name: en["overview.reading"] }).getAttribute("href")).toBe(COSTS_PATH);
  expect(screen.queryByText(en["platform.cost.unread"])).toBeNull();
});

test("who uses it: the environments that chose the shared instance, with the far ones warned", async () => {
  service();
  open();
  await ready();
  const users = part(en["platform.users"]);
  await users.findByRole("table");
  expect(users.getAllByRole("columnheader").map((h: HTMLElement) => h.textContent)).toEqual([
    en["domain.column.project"],
    en["domain.column.environment"],
    en["platform.users.region"],
    en["environment.column.status"],
  ]);
  // prd has its own instance: it is not here.
  expect(users.getAllByRole("row")).toHaveLength(3);
  // dev is in the file and not in the cloud.
  expect(cells(users, 1)).toEqual(["dev", "us-central1", en["overview.status.absent"]]);
  // uat runs far from the instance.
  expect(cells(users, 2)).toEqual(["uat", "southamerica-east1" + text("platform.users.far", { region: "us-central1" }), en["platform.users.online"]]);
  expect(users.getAllByRole("link", { name: "loja" })[0].getAttribute("href")).toBe("/console/projects/loja");
  expect(users.getByRole("link", { name: "uat" }).getAttribute("href")).toBe("/console/projects/loja/uat");
});

test("the rest of the platform lists the other resources, each leading to its screen under the platform", async () => {
  service();
  open();
  await ready();
  const rest = part(en["platform.rest"]);
  expect(rest.getAllByRole("rowheader").map((h: HTMLElement) => h.textContent)).toEqual(["aleogr-shared-stop", "aleogr-shared-backups"]);
  expect(cells(rest, 1)).toEqual([
    en["resource.kind.scheduled job"] + "Cloud Scheduler job",
    en["status.fine"],
    text("environment.detail.region", { value: "us-central1" }) +
      text("environment.detail.schedule", { value: "0 22 * * 1-5 America/Sao_Paulo" }) +
      text("environment.detail.lastResult", { value: "succeeded" }),
  ]);
  expect(rest.getByRole("link", { name: "aleogr-shared-backups" }).getAttribute("href")).toBe(`/console/platform/resource?box=${BOX}&id=id%2Faleogr-shared-backups`);
  // The instance is not repeated here.
  expect(rest.queryByText("aleogr-shared-us-central1")).toBeNull();
});

test("what was made outside in the box shows apart, under Not managed, and is absent when there is nothing", async () => {
  service();
  open();
  await ready();
  expect(screen.queryByRole("heading", { name: en["environment.notManaged"] })).toBeNull();
  vi.unstubAllGlobals();
  document.body.innerHTML = "";
  service(everything(cloudWith([instance()], { notManaged: [resource("handmade", "storage bucket", "fine", { managed: false })], notRead: [{ what: "Cloud Run jobs", kind: "refused", why: "not allowed" }] })));
  open();
  await ready();
  const outside = part(en["environment.notManaged"]);
  expect(outside.getByRole("link", { name: "handmade" }).getAttribute("href")).toBe(`/console/not-managed/resource?box=${BOX}&id=id%2Fhandmade`);
  expect(screen.getAllByText(text("environment.attention.notRead", { what: "Cloud Run jobs", why: "not allowed" })).length).toBeGreaterThan(0);
  expect(part(en["platform.rest"]).getByText(en["platform.rest.none"])).toBeTruthy();
});

test("a box with no instance, costs that cannot be read and project files not read are each said", async () => {
  service({ [CLOUD_API]: { body: cloudWith([bucket]) }, [PROJECTS_API]: { status: 409, body: { error: "not connected" } }, [COSTS_API]: { body: { able: false } } });
  open();
  await ready();
  expect(part(en["platform.instance"]).getByText(en["platform.instance.none"])).toBeTruthy();
  expect(await part(en["platform.users"]).findByText(en["platform.users.unread"])).toBeTruthy();
});

test("the cost says when it was not read, and when nothing was counted yet", async () => {
  service({ ...everything(), [COSTS_API]: { body: { able: false } } });
  open();
  await ready();
  expect(await screen.findByRole("link", { name: en["platform.cost.unread"] })).toBeTruthy();
  vi.unstubAllGlobals();
  document.body.innerHTML = "";
  service({ ...everything(), [COSTS_API]: { body: { able: true, platform: [] } } });
  open();
  await ready();
  expect(await screen.findByRole("link", { name: en["platform.cost.none"] })).toBeTruthy();
});

test("no environment chose the shared instance: the screen says so", async () => {
  service({ ...everything(), [PROJECTS_API]: { body: { projects: [] } } });
  open();
  await ready();
  expect(await part(en["platform.users"]).findByText(en["platform.users.none"])).toBeTruthy();
});

test("when the cloud was not read, the screen says why and leads to Connections", async () => {
  service({ [CLOUD_API]: { status: 409, body: { error: "expired" } } });
  open();
  const alert = await screen.findByRole("alert");
  expect(alert.textContent).toBe(en["environment.unread.cloud"] + " " + text("overview.unread.expired", { vendor: en["connections.vendor.gcp"] }) + " " + en["frame.warning.link"]);
  expect(within(alert).getByRole("link").getAttribute("href")).toBe(CONNECTIONS_PATH);
  // Not read is not the same as not created.
  expect(screen.queryByText(en["overview.platform.none"])).toBeNull();
});

test("the address of a resource of the platform is read back as the platform", () => {
  expect(resourcePath("platform", "b", "x/y")).toBe("/console/platform/resource?box=b&id=x%2Fy");
  expect(resourceAsked("/console/platform/resource", "?box=b&id=x%2Fy")).toEqual({ place: "platform", box: "b", id: "x/y" });
});

test("each column says where it goes in a narrow window, and no table scrolls sideways", async () => {
  service();
  open();
  await ready();
  // The kind of each column, in order, read from its title and from a row.
  const kinds = (name: string) => {
    const p = part(name);
    const of = (list: HTMLElement[]) => list.map((c) => c.className.replace("platform-", ""));
    const title = of(p.getAllByRole("columnheader"));
    const first = p.getAllByRole("row")[1];
    expect(of([within(first).getByRole("rowheader"), ...within(first).getAllByRole("cell")])).toEqual(title);
    return title;
  };
  await part(en["platform.users"]).findByRole("table");
  // Project and environment side by side; region and status on the line below.
  expect(kinds(en["platform.users"])).toEqual(["first", "second", "under", "under"]);
  // Resource and status side by side; kind and details on lines of their own.
  expect(kinds(en["platform.rest"])).toEqual(["first", "whole", "second", "whole"]);
  expect(document.querySelectorAll(".platform-records").length).toBe(2);
  // A row that folds is not laid out as a table any more: every part says
  // what it is in words of its own.
  for (const tag of ["table", "thead", "tbody", "tr", "th", "td"]) {
    for (const e of document.querySelectorAll(`.platform-records ${tag}`)) expect(e.getAttribute("role"), tag).toBeTruthy();
  }
});

// The buttons of the instance (docs/layout.md, "Shared platform").
const daily = resource("aleogr-shared-stop", "scheduled job", "fine", { fields: { when: "0 22 * * *", timeZone: "America/Sao_Paulo" } });
const network = resource("aleogr-shared", "private network", "fine");
const off = { status: "stopped", said: "STOPPED", fields: { engine: "POSTGRES_16", on: false, size: "db-f1-micro", address: "private" } };
function acting(cloud: unknown, tasks: { status: number; body: unknown }, search = "") {
  const sent: string[] = [];
  const said = everything(cloud);
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    if (init?.method === "POST") {
      sent.push(init.body as string);
      return Promise.resolve({ ok: tasks.status < 300, status: tasks.status, json: () => Promise.resolve(tasks.body) });
    }
    const { status = 200, body = {} } = said[url] ?? {};
    return Promise.resolve({ ok: status === 200, status, json: () => Promise.resolve(body) });
  });
  const leave = vi.fn();
  render(
    <I18nProvider>
      <Platform search={search} leave={leave} />
    </I18nProvider>,
  );
  return { sent, leave };
}
const stop = JSON.stringify({ kind: "shared instance", input: { on: false, hours: 0 } });

test("the instance says its address, when it stops by itself, and that nothing turns it on", async () => {
  service(everything(cloudWith([instance({ fields: { engine: "POSTGRES_16", on: true, size: "db-f1-micro", address: "private" } }), daily, network])));
  open();
  await ready();
  const it = part(en["platform.instance"]);
  expect(state()).toContain(text("platform.instance.stops", { time: "10:00 PM", zone: "America/Sao_Paulo" }));
  expect(said(it, en["platform.address"]).textContent).toBe(en["platform.address.private"]);
  expect(said(it, en["platform.shutdown"]).textContent).toBe(text("platform.shutdown.daily", { time: "10:00 PM" }) + "America/Sao_Paulo");
  expect(said(it, en["platform.start"]).textContent).toBe(en["platform.start.off"] + en["platform.start.change"]);
  // The private network is a kind the screen knows.
  expect(cells(part(en["platform.rest"]), 2)[0]).toContain(en["resource.kind.private network"]);
});

test("an address that is not only private is said, and a shutdown that is not there too", async () => {
  service(everything(cloudWith([instance({ fields: { on: true, address: "public and private" } })])));
  open();
  await ready();
  const it = part(en["platform.instance"]);
  expect(said(it, en["platform.address"]).textContent).toBe(en["platform.address.public"]);
  expect(said(it, en["platform.shutdown"]).textContent).toBe(en["platform.shutdown.none"]);
});

test("Stop asks in place, and only then starts the task that stops the instance", async () => {
  const { sent, leave } = acting(cloudWith([instance(), daily]), { status: 201, body: { id: "t-3" } });
  await ready();
  expect(screen.queryByRole("link", { name: en["platform.turnOn"] })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: en["platform.stop"] }));
  expect(sent).toEqual([]);
  expect(screen.getByText(en["platform.stop.about"], { exact: false })).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: en["automation.cancel"] }));
  expect(screen.queryByText(en["platform.stop.about"], { exact: false })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: en["platform.stop"] }));
  fireEvent.click(screen.getByRole("button", { name: en["platform.stop.yes"] }));
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t-3"));
  expect(sent).toEqual([stop]);
});

test("Stop without the access to write raises it, and stops on the way back", async () => {
  const first = acting(cloudWith([instance(), daily]), { status: 409, body: { error: "needs write" } });
  await ready();
  fireEvent.click(screen.getByRole("button", { name: en["platform.stop"] }));
  fireEvent.click(screen.getByRole("button", { name: en["platform.stop.yes"] }));
  await waitFor(() => expect(first.leave).toHaveBeenCalledWith(`/api/connections/gcp/raise?for=task&back=${encodeURIComponent("/console/platform")}`));
  cleanup();
  const back = acting(cloudWith([instance(), daily]), { status: 201, body: { id: "t-4" } }, "?gcp=raised");
  await waitFor(() => expect(back.leave).toHaveBeenCalledWith("/console/tasks/t-4"));
  expect(back.sent).toEqual([stop]);
});

test("an access that was not raised stops nothing and says so", async () => {
  window.sessionStorage.setItem("aleogr.platform.turn", stop);
  const { sent } = acting(cloudWith([instance(), daily]), { status: 201, body: { id: "t-5" } }, "?gcp=cancelled");
  expect(await screen.findByText(text("starting.failed.cancelled", { vendor: en["connections.vendor.gcp"] }))).toBeTruthy();
  expect(sent).toEqual([]);
});

test("a stopped instance offers Turn on, which leads to its own screen and starts nothing", async () => {
  const { sent } = acting(cloudWith([instance(off), daily]), { status: 201, body: { id: "t-6" } });
  await ready();
  expect(screen.getByRole("link", { name: en["platform.turnOn"] }).getAttribute("href")).toBe("/console/platform/turn-on");
  expect(screen.queryByRole("button", { name: en["platform.stop"] })).toBeNull();
  expect(sent).toEqual([]);
});

const starts = resource("aleogr-shared-start", "scheduled job", "fine", { fields: { when: "0 8 * * 1,2,3,4,5", timeZone: "America/Sao_Paulo" } });

test("the automatic start says its days and time, or that it is off, and leads to the page that changes it", async () => {
  service(everything(cloudWith([instance(off), starts, daily])));
  open();
  await ready();
  const it = said(part(en["platform.instance"]), en["platform.start"]);
  const when = text("platform.start.on", { days: "Mon, Tue, Wed, Thu, Fri", time: "8:00 AM" });
  expect(it.textContent).toContain(when);
  expect(within(it as HTMLElement).getByRole("link", { name: en["platform.start.change"] }).getAttribute("href")).toBe("/console/platform/start");
  expect(state()).toContain(text("platform.instance.startsItself", { when }));
  expect(said(part(en["platform.instance"]), en["platform.shutdown"]).textContent).toContain("10:00 PM");
  cleanup();
  service(everything(cloudWith([instance(off), daily])));
  open();
  await ready();
  expect(said(part(en["platform.instance"]), en["platform.start"]).textContent).toBe(en["platform.start.off"] + en["platform.start.change"]);
  expect(state()).toContain(en["platform.instance.waits"]);
});

const copyWith = (fields: Record<string, unknown>) =>
  resource("aleogr-shared-copy", "scheduled job", "fine", {
    fields: { when: "30 21 * * *", timeZone: "America/Sao_Paulo", runs: "https://workflowexecutions.googleapis.com/v1/projects/x/locations/us-central1/workflows/aleogr-shared-copy/executions", ...fields },
  });
const copySaid = async (shared: unknown[]) => {
  service(everything(cloudWith(shared)));
  open();
  await ready();
  return said(part(en["platform.instance"]), en["platform.copy"]);
};

test("with no nightly copy the instance says so and leads to the screen that creates it", async () => {
  const it = await copySaid([instance(), daily]);
  expect(it.textContent).toContain(en["platform.copy.none"]);
  expect(within(it as HTMLElement).getByRole("link", { name: en["platform.copy.create"] }).getAttribute("href")).toBe("/console/platform/copy");
});

const backups = (fields: Record<string, unknown>) => resource("aleogr-shared-k7m2-backups", "storage bucket", "fine", { fields });

test("the nightly copy says its time and the newest copy of each database, and the shutdown is still the shutdown", async () => {
  const it = await copySaid([instance(), copyWith({}), daily, backups({ copies: [{ database: "loja_dev_a4d2", at: "2026-12-30T00:30:41Z", size: "1200" }] })]);
  expect(it.textContent).toContain(text("platform.shutdown.daily", { time: "9:30 PM" }));
  expect(it.textContent).toContain("Newest copy of loja_dev_a4d2: Dec");
  expect(screen.queryByRole("link", { name: en["platform.copy.create"] })).toBeNull();
  expect(said(part(en["platform.instance"]), en["platform.shutdown"]).textContent).toContain(text("platform.shutdown.daily", { time: "10:00 PM" }));
});

test("a bucket with no copy yet and one whose copies could not be read are each said", async () => {
  expect((await copySaid([instance(), copyWith({}), backups({ copies: [] })])).textContent).toContain(en["platform.copy.never"]);
  cleanup();
  expect((await copySaid([instance(), copyWith({}), backups({ copiesUnread: "refused" })])).textContent).toContain(en["platform.copy.unread"]);
  cleanup();
  expect((await copySaid([instance(), copyWith({})])).textContent).toContain(en["platform.copy.unread"]);
});
