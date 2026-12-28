import { afterEach, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { type Connection } from "./Connections";
import { CLOUD_API } from "./Overview";
import { CreateCopy, CreatePlatform, PLATFORM_READY_API, TurnOn, clock, copyOf, daily, hoursUntil, shutdownOf } from "./PlatformTasks";

afterEach(() => {
  vi.unstubAllGlobals();
  window.sessionStorage.clear();
});

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) =>
  en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));

const gcp = (access: "read" | "write" = "read"): Connection => ({ vendor: "gcp", status: "connected", access }) as Connection;
const created = {
  name: "Create the shared platform",
  before: [
    { what: "Box aleogr-shared-k7m2: holds everything below", where: "Google Cloud" },
    { what: "Its disk, 10 GB", where: "us-central1", cost: "US$1.70 a month, always" },
  ],
  cost: "US$1.70 a month stopped, US$9.37 always on",
  costNote: "Prices of the vendor's list, read on Dec 18, 2026.",
  steps: ["one", "two"],
  needs: [{ vendor: "gcp", write: true }],
};
const turned = {
  name: "Turn the shared instance on",
  before: [{ what: "Turn the database instance on", where: "Google Cloud · us-central1", cost: "US$0.0105 an hour while it is on: about US$0.06 until it stops" }],
  cost: "US$0.0105 an hour",
  steps: ["one", "two", "three"],
  needs: [{ vendor: "gcp", write: true }],
};

type Call = { url: string; method: string; body?: string };
function service(answers: Record<string, (call: Call) => { status?: number; body?: unknown }>) {
  const calls: Call[] = [];
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    const call = { url, method: init?.method ?? "GET", body: init?.body as string | undefined };
    calls.push(call);
    const { status = 200, body = {} } = (answers[`${call.method} ${url}`] ?? answers[url] ?? (() => ({ status: 404 })))(call);
    return Promise.resolve({ ok: status >= 200 && status < 300, status, json: () => Promise.resolve(body) });
  });
  return calls;
}
const start = () => screen.getByRole("button", { name: en["automation.start"] }) as HTMLButtonElement;

function create(more: Record<string, (call: Call) => { status?: number; body?: unknown }> = {}, search = "") {
  const calls = service({
    [PLATFORM_READY_API]: () => ({ body: { share: "yes", exists: false } }),
    "POST /api/tasks/plan": () => ({ body: created }),
    ...more,
  });
  const leave = vi.fn();
  render(
    <I18nProvider>
      <CreatePlatform connections={[gcp()]} search={search} suffix="k7m2" leave={leave} />
    </I18nProvider>,
  );
  return { calls, leave };
}
const wanted = (alert = 80) => JSON.stringify({ kind: "shared platform", input: { suffix: "k7m2", alert } });

test("creating shows each thing with its cost and the total, and Start waits for the switch of the cost", async () => {
  const { calls, leave } = create({ "POST /api/tasks": () => ({ status: 201, body: { id: "t-1" } }) });
  expect(await screen.findByText("Its disk, 10 GB")).toBeTruthy();
  expect(screen.getByRole("heading", { name: en["platform.create"], level: 1 })).toBeTruthy();
  expect(screen.getByText("US$1.70 a month stopped, US$9.37 always on")).toBeTruthy();
  expect(screen.getByText(created.costNote)).toBeTruthy();
  expect(screen.getByText(en["platform.create.not"])).toBeTruthy();
  // Google's access is not given back by the task: the screen says so.
  expect(screen.getByText(en["new.access.raised.gcp"])).toBeTruthy();
  expect(calls.find((c) => c.url === "/api/tasks/plan")!.body).toBe(wanted());
  expect(start().disabled).toBe(true);
  fireEvent.click(screen.getByRole("switch", { name: new RegExp(en["platform.create.seen"]) }));
  expect(start().disabled).toBe(false);
  expect(calls.some((c) => c.url === "/api/tasks")).toBe(false);
  fireEvent.click(start());
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t-1"));
  expect(calls.find((c) => c.url === "/api/tasks")!.body).toBe(wanted());
  expect(screen.getByRole("link", { name: en["automation.cancel"] }).getAttribute("href")).toBe("/console/platform");
});

test("the amount of the spending alert is the operator's, and one that is not an amount starts nothing", async () => {
  const { calls } = create();
  const field = (await screen.findByLabelText(en["platform.create.alert"])) as HTMLInputElement;
  expect(field.value).toBe("80");
  fireEvent.change(field, { target: { value: "120" } });
  await waitFor(() => expect(calls.filter((c) => c.url === "/api/tasks/plan").pop()!.body).toBe(wanted(120)));
  fireEvent.change(field, { target: { value: "a lot" } });
  expect(await screen.findByText(en["platform.create.alert.invalid"])).toBeTruthy();
  expect(screen.queryByRole("button", { name: en["automation.start"] })).toBeNull();
});

test("without the role to share a network the screen says what is missing and Start stays off", async () => {
  create({ [PLATFORM_READY_API]: () => ({ body: { share: "no", exists: false } }) });
  expect(await screen.findByText(en["platform.create.role"])).toBeTruthy();
  expect(screen.getByRole("link", { name: en["platform.create.role.how"] }).getAttribute("href")).toMatch(/^https:\/\/cloud\.google\.com\//);
  fireEvent.click(screen.getByRole("switch", { name: new RegExp(en["platform.create.seen"]) }));
  expect(start().disabled).toBe(true);
});

test("a platform that already exists is not created again", async () => {
  const { calls } = create({ [PLATFORM_READY_API]: () => ({ body: { share: "yes", exists: true } }) });
  expect(await screen.findByText(en["platform.create.exists"])).toBeTruthy();
  expect(screen.queryByRole("button", { name: en["automation.start"] })).toBeNull();
  expect(screen.getByRole("link", { name: en["platform.back"] }).getAttribute("href")).toBe("/console/platform");
  expect(calls.some((c) => c.url === "/api/tasks")).toBe(false);
});

test("without the access to write, Start raises it at Google and the same platform starts on the way back", async () => {
  const first = create({ "POST /api/tasks": () => ({ status: 409, body: { error: "needs write" } }) });
  fireEvent.click(await screen.findByRole("switch", { name: new RegExp(en["platform.create.seen"]) }));
  fireEvent.click(start());
  await waitFor(() =>
    expect(first.leave).toHaveBeenCalledWith(`/api/connections/gcp/raise?for=task&back=${encodeURIComponent("/console/platform/create")}`),
  );
  cleanup();
  const leave = vi.fn();
  const calls = service({
    [PLATFORM_READY_API]: () => ({ body: { share: "yes", exists: false } }),
    "POST /api/tasks/plan": () => ({ body: created }),
    "POST /api/tasks": () => ({ status: 201, body: { id: "t-2" } }),
  });
  // Another name would be drawn now: what starts is what was shown.
  render(
    <I18nProvider>
      <CreatePlatform connections={[gcp("write")]} search="?gcp=raised" suffix="zzzz" leave={leave} />
    </I18nProvider>,
  );
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t-2"));
  expect(calls.find((c) => c.url === "/api/tasks")!.body).toBe(wanted());
});

test("an access that was not raised creates nothing and says so", async () => {
  window.sessionStorage.setItem("aleogr.platform.create", wanted());
  const { calls } = create({}, "?gcp=cancelled");
  expect(await screen.findByText(text("starting.failed.cancelled", { vendor: en["connections.vendor.gcp"] }))).toBeTruthy();
  expect(calls.some((c) => c.url === "/api/tasks")).toBe(false);
});

test("a name drawn has four characters the box accepts", async () => {
  const calls = service({ [PLATFORM_READY_API]: () => ({ body: { share: "unknown" } }), "POST /api/tasks/plan": () => ({ body: created }) });
  render(
    <I18nProvider>
      <CreatePlatform connections={[gcp()]} />
    </I18nProvider>,
  );
  await screen.findByText("Its disk, 10 GB");
  const sent = JSON.parse(calls.find((c) => c.url === "/api/tasks/plan")!.body!) as { input: { suffix: string } };
  expect(sent.input.suffix).toMatch(/^[a-z0-9]{4}$/);
});

const resource = (name: string, kind: string, more: Record<string, unknown> = {}) => ({ id: `id/${name}`, kind, name, status: "stopped", managed: true, ...more });
const cloud = (shared: unknown[]) => ({ projects: [{ name: "shared", environments: [{ name: "", box: { id: "aleogr-shared-k7m2" }, shared }] }] });
const instance = resource("aleogr-shared-us-central1", "database instance", { region: "us-central1", fields: { on: false } });
const shutdown = resource("aleogr-shared-stop", "scheduled job", { fields: { when: "0 22 * * *", timeZone: "America/Sao_Paulo" } });
// 4:00 PM in São Paulo: six hours until 10:00 PM.
const NOW = new Date("2026-12-18T19:00:00Z");

function turnOn(shared: unknown[], more: Record<string, (call: Call) => { status?: number; body?: unknown }> = {}) {
  const calls = service({ [CLOUD_API]: () => ({ body: cloud(shared) }), "POST /api/tasks/plan": () => ({ body: turned }), ...more });
  const leave = vi.fn();
  render(
    <I18nProvider>
      <TurnOn connections={[gcp()]} now={NOW} leave={leave} />
    </I18nProvider>,
  );
  return { calls, leave };
}

test("turning on shows the price of an hour and until when, and Start waits for the switch", async () => {
  const { calls, leave } = turnOn([instance, shutdown], { "POST /api/tasks": () => ({ status: 201, body: { id: "t-7" } }) });
  expect(await screen.findByText(turned.before[0].cost)).toBeTruthy();
  expect(screen.getByText("aleogr-shared-us-central1 · Google Cloud · us-central1")).toBeTruthy();
  expect(screen.getByText(text("platform.turnOn.until", { time: "10:00 PM", zone: "America/Sao_Paulo" }))).toBeTruthy();
  const wanted = JSON.stringify({ kind: "shared instance", input: { on: true, hours: 6 } });
  expect(calls.find((c) => c.url === "/api/tasks/plan")!.body).toBe(wanted);
  expect(start().disabled).toBe(true);
  fireEvent.click(screen.getByRole("switch", { name: new RegExp(en["platform.turnOn.seen"]) }));
  fireEvent.click(start());
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t-7"));
  expect(calls.find((c) => c.url === "/api/tasks")!.body).toBe(wanted);
});

test("with no automatic shutdown found the screen says the instance stays on", async () => {
  turnOn([instance]);
  expect(await screen.findByText(en["platform.turnOn.until.never"])).toBeTruthy();
});

test("with no instance there is nothing to turn on", async () => {
  const { calls } = turnOn([shutdown]);
  expect(await screen.findByText(en["platform.turnOn.none"])).toBeTruthy();
  expect(screen.queryByRole("button", { name: en["automation.start"] })).toBeNull();
  expect(calls.some((c) => c.url === "/api/tasks/plan")).toBe(false);
});

test("a shutdown of every day is read, any other schedule is not, and the hours until it are counted in its time zone", () => {
  expect(daily("0 22 * * *")).toEqual({ hour: 22, minute: 0 });
  expect(daily("30 7 * * *")).toEqual({ hour: 7, minute: 30 });
  expect(daily("0 22 * * 1-5")).toBeNull();
  expect(daily("0 25 * * *")).toBeNull();
  expect(clock("en", { hour: 22, minute: 0 })).toBe("10:00 PM");
  expect(hoursUntil({ hour: 22, minute: 0 }, "America/Sao_Paulo", NOW)).toBe(6);
  expect(hoursUntil({ hour: 22, minute: 0 }, "America/Sao_Paulo", new Date("2026-12-19T01:30:00Z"))).toBe(23.5);
  // At the very minute, it is the next day's.
  expect(hoursUntil({ hour: 22, minute: 0 }, "America/Sao_Paulo", new Date("2026-12-19T01:00:00Z"))).toBe(24);
  expect(hoursUntil({ hour: 22, minute: 0 }, "Nowhere/None", NOW)).toBe(0);
});

const copy = resource("aleogr-shared-copy", "scheduled job", {
  fields: { when: "30 21 * * *", timeZone: "America/Sao_Paulo", runs: "https://workflowexecutions.googleapis.com/v1/projects/aleogr-shared-k7m2/locations/us-central1/workflows/aleogr-shared-copy/executions" },
});

test("the schedule that starts the copy is not taken for the automatic shutdown", () => {
  const all = [copy, shutdown] as never[];
  expect(shutdownOf(all)).toBe(shutdown);
  expect(copyOf(all)).toBe(copy);
  expect(copyOf([shutdown] as never[])).toBeUndefined();
});

test("creating the nightly copy shows its plan and starts with no switch, since it is free", async () => {
  const plan = { name: "Create the nightly copy", project: "shared", before: [{ what: "Workflow aleogr-shared-copy", where: "us-central1", cost: "Free up to 5,000 steps a month" }], steps: ["Find the shared platform"], needs: [{ vendor: "gcp", write: true }] };
  const calls = service({ "POST /api/tasks/plan": () => ({ body: plan }), "POST /api/tasks": () => ({ status: 201, body: { id: "t-9" } }) });
  const leave = vi.fn();
  render(
    <I18nProvider>
      <CreateCopy connections={[gcp("write")]} leave={leave} />
    </I18nProvider>,
  );
  expect(await screen.findByText("Free up to 5,000 steps a month")).toBeTruthy();
  expect(screen.getByText(en["platform.copy.not"])).toBeTruthy();
  expect(screen.queryByRole("switch")).toBeNull();
  fireEvent.click(start());
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t-9"));
  expect(calls.find((c) => c.url === "/api/tasks")!.body).toBe(JSON.stringify({ kind: "nightly copy", input: {} }));
});
