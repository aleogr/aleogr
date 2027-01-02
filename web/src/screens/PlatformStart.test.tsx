import { afterEach, expect, test, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { type Connection } from "./Connections";
import { CLOUD_API } from "./Overview";
import { AutomaticStart, schedulesIn, startWords, weekly } from "./PlatformStart";
import { shutdownOf, startOf } from "./PlatformTasks";

afterEach(() => {
  vi.unstubAllGlobals();
  window.sessionStorage.clear();
});

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) =>
  en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));
const resource = (name: string, kind: string, more: Record<string, unknown> = {}) => ({ id: `id/${name}`, kind, name, status: "fine", managed: true, ...more });
const RUNS = "https://sqladmin.googleapis.com/v1/projects/aleogr-shared-k7m2/instances/aleogr-shared-us-central1";
const instance = resource("aleogr-shared-us-central1", "database instance", { region: "us-central1", fields: { on: false } });
const shutdown = resource("aleogr-shared-stop", "scheduled job", { fields: { when: "0 22 * * *", timeZone: "America/Sao_Paulo", runs: RUNS } });
const starts = (when: string) => resource("aleogr-shared-start", "scheduled job", { fields: { when, timeZone: "America/Sao_Paulo", runs: RUNS } });
const other = resource("loja-cleanup", "scheduled job", { fields: { when: "0 6 * * *" } });
const cloud = (shared: unknown[], more: Record<string, unknown> = {}) => ({
  projects: [
    { name: "shared", environments: [{ name: "", box: { id: "aleogr-shared-k7m2" }, shared }] },
    { name: "loja", environments: [{ name: "dev", box: { id: "b" }, components: [{ name: "cleanup", resources: [other] }] }] },
  ],
  ...more,
});
const plan = {
  name: "Turn the shared instance on by itself",
  before: [
    { what: "Hours on, 14 on each day chosen", where: "Google Cloud", now: "Only when you turn it on", cost: "About US$3.19, for 304 hours" },
    { what: "Total", where: "Google Cloud", now: "US$1.70, plus the hours you turn it on", cost: "About US$4.89" },
  ],
  cost: "About US$4.89 a month",
  costNote: "Prices of the vendor's list.",
  steps: ["one", "two", "three"],
  needs: [{ vendor: "gcp", write: true }],
};

type Call = { url: string; method: string; body?: string };
function open(shared: unknown[], more: Record<string, unknown> = {}, search = "") {
  const calls: Call[] = [];
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    const call = { url, method: init?.method ?? "GET", body: init?.body as string | undefined };
    calls.push(call);
    const body = url === CLOUD_API ? cloud(shared, more) : url === "/api/tasks/plan" ? plan : { id: "t-1" };
    return Promise.resolve({ ok: true, status: url === "/api/tasks" ? 201 : 200, json: () => Promise.resolve(body) });
  });
  const leave = vi.fn();
  render(
    <I18nProvider>
      <AutomaticStart connections={[{ vendor: "gcp", status: "connected", access: "write" } as Connection]} search={search} leave={leave} />
    </I18nProvider>,
  );
  return { calls, leave, asked: () => JSON.parse(calls.filter((c) => c.url === "/api/tasks/plan").pop()!.body!) };
}
const itself = () => screen.findByRole("switch", { name: new RegExp(en["platform.start.itself"]) }) as Promise<HTMLInputElement>;
const day = (name: string) => screen.getByRole("button", { name });
const start = () => screen.getByRole("button", { name: en["automation.start"] }) as HTMLButtonElement;
const seen = () => screen.findByRole("switch", { name: new RegExp(en["platform.start.seen"]) }) as Promise<HTMLInputElement>;

test("it is born off, and with nothing changed there is nothing to start", async () => {
  const { calls } = open([instance, shutdown]);
  expect((await itself()).checked).toBe(false);
  expect(screen.getByText(en["platform.start.same"])).toBeTruthy();
  expect(screen.queryByText(en["platform.start.days"])).toBeNull();
  expect(screen.queryByRole("button", { name: en["automation.start"] })).toBeNull();
  expect(calls.some((c) => c.url === "/api/tasks/plan")).toBe(false);
});

test("switched on, it compares the month now and after, and Start waits for the switch of the cost", async () => {
  const { calls, leave, asked } = open([instance, shutdown]);
  fireEvent.click(await itself());
  const table = within(await screen.findByRole("region", { name: en["platform.start.cost"] }));
  expect(table.getAllByRole("columnheader").map((h) => h.textContent)).toEqual([en["new.column.what"], en["new.column.now"], en["new.column.after"]]);
  expect(table.getAllByRole("row").pop()!.textContent).toBe("TotalUS$1.70, plus the hours you turn it onAbout US$4.89");
  // Working days at 8 AM come chosen; two other schedules were counted.
  const wanted = { kind: "automatic start", input: { on: true, days: [1, 2, 3, 4, 5], time: "08:00", has: "", schedules: 2 } };
  expect(asked()).toEqual(wanted);
  expect(day("Mon").getAttribute("aria-pressed")).toBe("true");
  expect(day("Sat").getAttribute("aria-pressed")).toBe("false");
  expect(start().disabled).toBe(true);
  fireEvent.click(await seen());
  expect(start().disabled).toBe(false);
  fireEvent.click(start());
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t-1"));
  expect(JSON.parse(calls.find((c) => c.url === "/api/tasks")!.body!)).toEqual(wanted);
});

test("another day or another time is another cost, which has to be seen again", async () => {
  const { asked } = open([instance, shutdown]);
  fireEvent.click(await itself());
  fireEvent.click(await seen());
  fireEvent.click(day("Sat"));
  expect((await seen()).checked).toBe(false);
  expect(asked().input.days).toEqual([1, 2, 3, 4, 5, 6]);
  fireEvent.click(day("Mon"));
  fireEvent.change(screen.getByLabelText(en["platform.start.time"]), { target: { value: "09:30" } });
  await waitFor(() => expect(asked().input).toEqual({ on: true, days: [2, 3, 4, 5, 6], time: "09:30", has: "", schedules: 2 }));
});

test("with no day chosen nothing is asked, and the page says so", async () => {
  open([instance, shutdown]);
  fireEvent.click(await itself());
  for (const name of ["Mon", "Tue", "Wed", "Thu", "Fri"]) fireEvent.click(day(name));
  expect(screen.getByText(en["platform.start.noDay"])).toBeTruthy();
  expect(screen.queryByRole("button", { name: en["automation.start"] })).toBeNull();
});

test("one that is on shows its days and time, and turning it off asks for no cost", async () => {
  const { leave, asked } = open([instance, shutdown, starts("30 9 * * 1,3")]);
  expect((await itself()).checked).toBe(true);
  expect(day("Wed").getAttribute("aria-pressed")).toBe("true");
  expect((screen.getByLabelText(en["platform.start.time"]) as HTMLInputElement).value).toBe("09:30");
  expect(screen.getByText(en["platform.start.same"])).toBeTruthy();
  fireEvent.click(await itself());
  await screen.findByRole("region", { name: en["platform.start.cost"] });
  // The one that is there is not one of the others.
  expect(asked()).toEqual({ kind: "automatic start", input: { on: false, days: [], time: "", has: "30 9 * * 1,3", schedules: 2 } });
  expect(screen.queryByRole("switch", { name: new RegExp(en["platform.start.seen"]) })).toBeNull();
  fireEvent.click(start());
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t-1"));
});

test("one with a schedule the console does not write is said, and can be turned off", async () => {
  const { asked } = open([instance, shutdown, starts("*/5 * * * *")]);
  expect((await itself()).checked).toBe(true);
  expect(screen.getByText(text("platform.start.other", { when: "*/5 * * * *" }))).toBeTruthy();
  fireEvent.click(await itself());
  await screen.findByRole("region", { name: en["platform.start.cost"] });
  expect(asked().input.has).toBe("*/5 * * * *");
});

test("with no instance there is nothing to turn on", async () => {
  open([shutdown]);
  expect(await screen.findByText(en["platform.turnOn.none"])).toBeTruthy();
  expect(screen.queryByRole("switch")).toBeNull();
});

test("back with the access raised, what was shown starts, and no other", async () => {
  const body = JSON.stringify({ kind: "automatic start", input: { on: true, days: [1], time: "07:00", has: "", schedules: 2 } });
  window.sessionStorage.setItem("aleogr.platform.start", body);
  const { calls, leave } = open([instance, shutdown], {}, "?gcp=raised");
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t-1"));
  expect(calls.find((c) => c.url === "/api/tasks")!.body).toBe(body);
});

test("the start is not taken for the shutdown, nor the other way round", () => {
  const all = [starts("0 8 * * 1"), shutdown] as never[];
  expect(shutdownOf(all)).toBe(shutdown);
  expect(startOf(all)).toBe(all[0]);
  expect(startOf([shutdown] as never[])).toBeUndefined();
});

test("the schedules of every box are counted, and one box not read makes the count unknown", () => {
  const loose = { box: { id: "x" }, resources: [other] };
  expect(schedulesIn(cloud([shutdown, starts("0 8 * * 1")], { notManaged: [loose] }) as never)).toBe(4);
  const unread = (kind: string) => ({ notManaged: [{ ...loose, notRead: [{ what: "Cloud Scheduler jobs", kind, why: "" }] }] });
  expect(schedulesIn(cloud([shutdown], unread("refused")) as never)).toBeNull();
  // Where the vendor's scheduler is off there is none.
  expect(schedulesIn(cloud([shutdown], unread("turned off")) as never)).toBe(3);
});

test("a schedule is written in words when it is one the console writes", () => {
  const t = ((key: keyof typeof en, values: Record<string, string>) => text(key, values)) as never;
  expect(weekly("0 8 * * 1,2")).toEqual({ days: [1, 2], time: "08:00" });
  expect(weekly("0 8 * * *")).toEqual({ days: [0, 1, 2, 3, 4, 5, 6], time: "08:00" });
  expect(weekly("0 8 1 * *")).toBeNull();
  expect(weekly("0 25 * * 1")).toBeNull();
  expect(startWords(t, "en", "0 8 * * 0,1,2")).toBe("Mon, Tue, Sun at 8:00 AM");
  expect(startWords(t, "en", "5 13 * * *")).toBe("Every day at 1:05 PM");
  expect(startWords(t, "en", "*/5 * * * *")).toBe("*/5 * * * *");
});
