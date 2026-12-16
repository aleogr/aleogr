import { afterEach, expect, test, vi } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { COSTS_API, COSTS_PATH, Costs, added, monthAsked, monthMoved, type CostsAnswer, type Money } from "./Costs";

afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) =>
  en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));

const brl = (gross: number, credits = 0): Money[] => [{ currency: "BRL", gross, credits, net: gross + credits }];

// January 2026 so far, and the whole December before it.
const january: CostsAnswer = {
  able: true,
  from: "2026-01-01T00:00:00Z",
  to: "2026-02-01T00:00:00Z",
  countedUntil: "2026-01-14T10:00:00Z",
  lastCounted: "2026-01-14T10:00:00Z",
  projects: [
    {
      name: "loja",
      environments: [
        { name: "dev", box: "aleogr-dev-loja-b7c1", costs: brl(300_000) },
        { name: "uat", box: "aleogr-uat-loja-c2d3", costs: brl(2_000_000, -500_000) },
      ],
      total: brl(2_300_000, -500_000),
    },
  ],
  platform: [{ box: "aleogr-shared-k7m2", name: "shared", costs: brl(4_000_000) }],
  mislabelled: [],
  notManaged: [{ box: "by-hand", name: "By hand", costs: brl(20_000) }],
  other: [
    { box: "", costs: brl(40_000) },
    { box: "gone-box", costs: brl(30_000) },
  ],
  total: brl(6_390_000, -500_000),
};
const december: CostsAnswer = {
  able: true,
  from: "2025-12-01T00:00:00Z",
  to: "2026-01-01T00:00:00Z",
  countedUntil: "2026-01-01T00:00:00Z",
  lastCounted: "2026-01-14T10:00:00Z",
  projects: [
    {
      name: "loja",
      environments: [
        { name: "dev", box: "aleogr-dev-loja-b7c1", costs: [] },
        { name: "uat", box: "aleogr-uat-loja-c2d3", costs: brl(99_000_000) },
      ],
      total: brl(99_000_000),
    },
  ],
  platform: [{ box: "aleogr-shared-k7m2", name: "shared", costs: [] }],
  mislabelled: [],
  notManaged: [{ box: "old-hand", name: "Old hand", costs: brl(1_000_000) }],
  other: [],
  total: brl(100_000_000),
};
// A month with nothing in it; last: up to when the vendor has counted at all.
const empty = (from: string, last?: string): CostsAnswer => ({
  able: true,
  from,
  to: monthMoved(from.slice(0, 7), 1) + "-01T00:00:00Z",
  lastCounted: last,
  projects: [],
  platform: [],
  mislabelled: [],
  notManaged: [],
  other: [],
  total: [],
});

type Answer = { ok: boolean; status: number; json: () => Promise<unknown> };
const answers = (body: unknown, status = 200): Answer => ({ ok: status === 200, status, json: () => Promise.resolve(body) });

// The service of the test: an answer for each address asked.
function service(by: Record<string, Answer | (() => Answer)>) {
  const calls: string[] = [];
  vi.stubGlobal("fetch", (url: string) => {
    calls.push(url);
    const answer = by[url];
    if (!answer) return Promise.reject(new Error("no answer for " + url));
    return Promise.resolve(typeof answer === "function" ? answer() : answer);
  });
  return calls;
}
const twoMonths = () => service({ [COSTS_API]: answers(january), [`${COSTS_API}?month=2025-12`]: answers(december) });

const today = new Date("2026-01-15T12:00:00Z");
function open(search = "", turn = 0) {
  return render(
    <I18nProvider>
      <Costs search={search} turn={turn} today={today} />
    </I18nProvider>,
  );
}

// The amounts of the row with this name, in the table with this title.
async function row(table: string, name: string): Promise<string[]> {
  const found = within(await screen.findByRole("table", { name: table })).getByRole("row", { name: new RegExp("^" + name) });
  return within(found)
    .getAllByRole("cell")
    .map((cell) => cell.textContent ?? "");
}
// "R$ 1.234,50 before" to millionths, to add what the screen says.
const read = (cell: string) => Math.round(Number(cell.replace(/[^\d.-]/g, "").replace(/^(-?\d+\.\d\d).*$/, "$1")) * 1_000_000);

test("the month in the address is taken only when it is a month", () => {
  expect(monthAsked("?month=2026-10")).toBe("2026-10");
  expect(monthAsked("")).toBeNull();
  expect(monthAsked("?month=2026-13")).toBeNull();
  expect(monthAsked("?month=tomorrow")).toBeNull();
  expect(monthMoved("2026-01", -1)).toBe("2025-12");
  expect(monthMoved("2026-12", 1)).toBe("2027-01");
});

test("amounts are added each currency apart", () => {
  const usd: Money[] = [{ currency: "USD", gross: 7, credits: 0, net: 7 }];
  expect(added([brl(10, -4), usd, brl(5)])).toEqual([
    { currency: "BRL", gross: 15, credits: -4, net: 11 },
    { currency: "USD", gross: 7, credits: 0, net: 7 },
  ]);
  expect(added([])).toEqual([]);
});

test("it reads the month and the month before it, and says the two periods differ", async () => {
  const calls = twoMonths();
  open();
  expect(await screen.findByRole("heading", { name: en["costs.title"], level: 1 })).toBeTruthy();
  const summary = await screen.findByRole("table", { name: en["costs.summary"] });
  expect(calls).toEqual([COSTS_API, `${COSTS_API}?month=2025-12`]);
  const titles = within(summary)
    .getAllByRole("columnheader")
    .map((h) => h.textContent);
  expect(titles).toEqual([
    en["costs.summary.what"],
    text("costs.month.soFar", { month: "January 2026" }),
    text("costs.month.whole", { month: "December 2025" }),
  ]);
  expect(screen.getByText(en["costs.delay"])).toBeTruthy();
  expect(screen.getByText(/BRL/).textContent).toContain("January 2026");
  expect(screen.getByText(/BRL/).textContent).toContain("counted up to");
});

test("the total of the summary is the sum of the parts", async () => {
  twoMonths();
  open();
  for (const column of [0, 1]) {
    const total = (await row(en["costs.summary"], en["costs.summary.net"]))[column];
    const parts = [
      (await row(en["costs.platform"], en["costs.total"]))[column],
      (await row("loja", text("costs.totalOf", { name: "loja" })))[column],
      (await row(en["place.notManaged"], en["costs.total"]))[column],
    ];
    expect(parts.map(read).reduce((a, b) => a + b, 0)).toBe(read(total));
    expect(read(total)).toBe(column === 0 ? 5_890_000 : 100_000_000);
  }
  // Usage and credits are said apart, and add up to what is paid.
  const gross = read((await row(en["costs.summary"], en["costs.summary.gross"]))[0]);
  const credits = read((await row(en["costs.summary"], en["costs.summary.credits"]))[0]);
  expect([gross, credits]).toEqual([6_390_000, -500_000]);
});

test("each part has its lines, and a line of one month only still shows", async () => {
  twoMonths();
  open();
  // An environment without spending shows zero; it does not disappear.
  expect((await row("loja", "dev")).map(read)).toEqual([300_000, 0]);
  // Credits show under the amount they took from.
  const uat = await row("loja", "uat");
  expect(read(uat[0])).toBe(1_500_000);
  expect(uat[0]).toContain(text("costs.beforeCredits", { amount: "" }).trim());
  expect(uat[1]).not.toContain(text("costs.beforeCredits", { amount: "" }).trim());
  expect((await row(en["costs.platform"], "shared")).map(read)).toEqual([4_000_000, 0]);
  // Not managed: made outside, gone from the account, tied to no box.
  expect((await row(en["place.notManaged"], "By hand")).map(read)).toEqual([20_000, 0]);
  expect((await row(en["place.notManaged"], "Old hand")).map(read)).toEqual([0, 1_000_000]);
  expect((await row(en["place.notManaged"], "gone-box")).map(read)).toEqual([30_000, 0]);
  expect((await row(en["place.notManaged"], en["costs.noBox"])).map(read)).toEqual([40_000, 0]);
  expect(screen.getByText(en["costs.gone"])).toBeTruthy();
  expect(screen.queryByRole("table", { name: en["costs.mislabelled"] })).toBeNull();
  // The platform leads to its place, a box made outside to Not managed.
  expect(screen.getByRole("link", { name: "shared" }).getAttribute("href")).toBe("/console/platform");
  expect(screen.getByRole("link", { name: "By hand" }).getAttribute("href")).toBe("/console/not-managed");
});

test("the current month leads only to the earlier one; a past month leads both ways", async () => {
  twoMonths();
  const first = open();
  const months = within(await screen.findByRole("navigation", { name: en["costs.months"] }));
  expect(months.getByRole("link", { name: en["costs.earlier"] }).getAttribute("href")).toBe(`${COSTS_PATH}?month=2025-12`);
  expect(months.queryByRole("link", { name: en["costs.later"] })).toBeNull();
  first.unmount();

  const calls = service({ [`${COSTS_API}?month=2025-11`]: answers(empty("2025-11-01T00:00:00Z", "2026-01-14T10:00:00Z")), [`${COSTS_API}?month=2025-10`]: answers(empty("2025-10-01T00:00:00Z", "2026-01-14T10:00:00Z")) });
  open("?month=2025-11");
  const past = within(await screen.findByRole("navigation", { name: en["costs.months"] }));
  expect(calls).toEqual([`${COSTS_API}?month=2025-11`, `${COSTS_API}?month=2025-10`]);
  expect(past.getByRole("link", { name: en["costs.earlier"] }).getAttribute("href")).toBe(`${COSTS_PATH}?month=2025-10`);
  expect(past.getByRole("link", { name: en["costs.later"] }).getAttribute("href")).toBe(`${COSTS_PATH}?month=2025-12`);
  // Both columns are whole months.
  expect(screen.getAllByText(text("costs.month.whole", { month: "November 2025" })).length).toBeGreaterThan(0);
  expect(screen.getAllByText(text("costs.month.whole", { month: "October 2025" })).length).toBeGreaterThan(0);
  expect(screen.queryByRole("alert")).toBeNull();
});

test("with every past month counted to its end there is no warning", async () => {
  twoMonths();
  open();
  await screen.findByRole("table", { name: en["costs.summary"] });
  expect(screen.queryByRole("alert")).toBeNull();
});

test("a past month the vendor has not counted to its end is not called whole, and a warning says up to when", async () => {
  // The export stops on 8 December: December is partly there, January not at all.
  const partly = { ...december, countedUntil: "2025-12-08T23:00:00Z", lastCounted: "2025-12-08T23:00:00Z" };
  service({ [COSTS_API]: answers(empty("2026-01-01T00:00:00Z", "2025-12-08T23:00:00Z")), [`${COSTS_API}?month=2025-12`]: answers(partly) });
  open();
  const upTo = text("costs.month.upTo", { month: "December 2025", day: "Dec 8, 2025" });
  expect((await screen.findAllByText(upTo)).length).toBeGreaterThan(0);
  expect(screen.queryByText(text("costs.month.whole", { month: "December 2025" }))).toBeNull();
  const warning = screen.getByRole("alert").textContent ?? "";
  expect(warning).toContain(en["costs.partial"].split("{when}")[0]);
  expect(warning).toContain("Dec 8, 2025");
});

test("a month that ends exactly where the vendor stopped counting is whole", async () => {
  const last = "2026-01-01T00:00:00Z";
  service({ [COSTS_API]: answers(empty("2026-01-01T00:00:00Z", last)), [`${COSTS_API}?month=2025-12`]: answers({ ...december, lastCounted: last }) });
  open();
  expect((await screen.findAllByText(text("costs.month.whole", { month: "December 2025" }))).length).toBeGreaterThan(0);
  expect(screen.queryByRole("alert")).toBeNull();
});

test("a past month shown first that is not whole says so too", async () => {
  const last = "2025-12-08T23:00:00Z";
  service({
    [`${COSTS_API}?month=2025-12`]: answers({ ...december, countedUntil: last, lastCounted: last }),
    [`${COSTS_API}?month=2025-11`]: answers(empty("2025-11-01T00:00:00Z", last)),
  });
  open("?month=2025-12");
  expect((await screen.findAllByText(text("costs.month.upTo", { month: "December 2025", day: "Dec 8, 2025" }))).length).toBeGreaterThan(0);
  expect(screen.getAllByText(text("costs.month.whole", { month: "November 2025" })).length).toBeGreaterThan(0);
  expect(screen.getByRole("alert")).toBeTruthy();
});

test("when the vendor has counted nothing at all, the month before is not called whole and a warning says so", async () => {
  service({ [COSTS_API]: answers(empty("2026-01-01T00:00:00Z")), [`${COSTS_API}?month=2025-12`]: answers(empty("2025-12-01T00:00:00Z")) });
  open();
  expect((await screen.findAllByText(text("costs.month.none", { month: "December 2025" }))).length).toBeGreaterThan(0);
  expect(screen.getByRole("alert").textContent).toBe(en["costs.partial.none"]);
});

test("the month before the current one leads forward to the address without a month", async () => {
  service({ [`${COSTS_API}?month=2025-12`]: answers(december), [`${COSTS_API}?month=2025-11`]: answers(empty("2025-11-01T00:00:00Z")) });
  open("?month=2025-12");
  const months = within(await screen.findByRole("navigation", { name: en["costs.months"] }));
  expect(months.getByRole("link", { name: en["costs.later"] }).getAttribute("href")).toBe(COSTS_PATH);
});

test("a month with nothing counted says so and keeps the summary and the parts that always stay", async () => {
  service({ [COSTS_API]: answers(empty("2026-01-01T00:00:00Z")), [`${COSTS_API}?month=2025-12`]: answers(empty("2025-12-01T00:00:00Z")) });
  open();
  expect(await screen.findByText(new RegExp(en["costs.notCounted"]))).toBeTruthy();
  expect((await row(en["costs.summary"], en["costs.summary.net"]))).toEqual([en["costs.nothing"], en["costs.nothing"]]);
  expect(screen.getByText(en["costs.platform.none"])).toBeTruthy();
  expect(screen.getByText(en["costs.projects.none"])).toBeTruthy();
  expect(screen.queryByRole("table", { name: en["place.notManaged"] })).toBeNull();
});

test("without the connection it says so and leads to Connections", async () => {
  const calls = service({ [COSTS_API]: answers({ error: "not connected" }, 409) });
  open();
  expect((await screen.findByRole("alert")).textContent).toContain(en["costs.notConnected"]);
  expect(screen.getByRole("link", { name: en["frame.warning.link"] }).getAttribute("href")).toBe("/console/connections");
  expect(calls).toEqual([COSTS_API]);
});

test("a connection that expired is told apart from one that was never made", async () => {
  service({ [COSTS_API]: answers({ error: "expired", detail: "expired" }, 409) });
  open();
  expect((await screen.findByRole("alert")).textContent).toContain(en["costs.expired"]);
  expect(screen.getByRole("link", { name: en["frame.warning.link"] }).getAttribute("href")).toBe("/console/connections");
});

test("an account that may not read the export is told so", async () => {
  service({ [COSTS_API]: answers({ error: "refused" }, 403) });
  open();
  expect((await screen.findByRole("alert")).textContent).toBe(en["costs.refused"]);
});

test("when the console cannot read costs it says why, with no table", async () => {
  service({ [COSTS_API]: answers({ able: false, why: "from the service" }) });
  open();
  expect(await screen.findByText(en["costs.unable"])).toBeTruthy();
  expect(screen.queryByRole("table")).toBeNull();
});

test("a reading that fails can be made again", async () => {
  let fails = true;
  const calls = service({
    [COSTS_API]: () => (fails ? answers({}, 502) : answers(january)),
    [`${COSTS_API}?month=2025-12`]: answers(december),
  });
  open();
  expect((await screen.findByRole("alert")).textContent).toBe(en["costs.unread"]);
  fails = false;
  fireEvent.click(screen.getByRole("button", { name: en["costs.again"] }));
  expect(await screen.findByRole("table", { name: en["costs.summary"] })).toBeTruthy();
  expect(calls.filter((url) => url === COSTS_API).length).toBe(2);
});

test("reading again from the frame reads the costs again", async () => {
  const calls = twoMonths();
  const first = open("", 0);
  await screen.findByRole("table", { name: en["costs.summary"] });
  first.rerender(
    <I18nProvider>
      <Costs search="" turn={1} today={today} />
    </I18nProvider>,
  );
  await screen.findByRole("table", { name: en["costs.summary"] });
  expect(calls.filter((url) => url === COSTS_API).length).toBe(2);
});
