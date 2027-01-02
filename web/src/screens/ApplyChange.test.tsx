import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { ApplyChange, applyAsked, applyPath, changesApi } from "./ApplyChange";
import type { Connection } from "./Connections";
import { Environment } from "./Environment";
import { CLOUD_API, PROJECTS_API } from "./Overview";
import { TASKS_API, TASKS_PLAN_API } from "./starting";

beforeEach(() => window.sessionStorage.clear());
afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) => en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));
const at = { owner: "example-org", name: "loja-repo", project: "loja", environment: "uat" };
const has = {
  box: "aleogr-uat-loja-c2d3",
  region: "us-central1",
  changes: [
    { what: "program", component: "docs", kind: "static site" },
    { what: "path", component: "docs", after: "/docs" },
    { what: "schedule", component: "cleanup", now: "0 3 * * *" },
    { what: "database", component: "web", kind: "service", after: "yes" },
  ],
  door: { web: "main", docs: "path" },
};
const connections = [{ vendor: "gcp", status: "connected", access: "read" }] as Connection[];
const plan = { name: "x", before: [{ what: "Make it", where: "Google Cloud" }], cost: "No cost", steps: ["a"], needs: [{ vendor: "gcp", write: true }] };
function service(said: { status?: number; body: unknown } = { body: { has } }, asked: unknown = plan) {
  const sent: { url: string; body: string }[] = [];
  const content = { name: "loja", displayName: "Loja", components: [], environments: [{ name: "uat", versions: { source: "latest" }, tenants: [] }] };
  const answers: Record<string, { status?: number; body: unknown }> = {
    [PROJECTS_API]: { body: { projects: [{ repository: { owner: at.owner, name: at.name, link: "x" }, file: { found: true, valid: true, content } }] } },
    [CLOUD_API]: { body: { projects: [{ name: "loja", environments: [{ name: "uat", box: { id: has.box } }] }] } },
    [changesApi(at, "loja", "uat")]: said,
    [TASKS_PLAN_API]: { body: asked },
    [TASKS_API]: { status: 201, body: { id: "t1" } },
  };
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    if (init?.method === "POST") sent.push({ url, body: String(init.body) });
    const a = answers[url] ?? { status: 500, body: {} };
    return Promise.resolve(new Response(JSON.stringify(a.body), { status: a.status ?? 200 }));
  });
  return sent;
}
const shown = (what: React.ReactNode) => render(<I18nProvider>{what}</I18nProvider>);

test("the address names the project and the environment", () => {
  expect(applyAsked(applyPath("loja", "uat"))).toEqual({ project: "loja", environment: "uat" });
  expect(applyAsked("/console/projects/loja/uat")).toBeNull();
});

test("the environment says what the cloud does not have, and leads to the page that makes it", async () => {
  service();
  shown(<Environment project="loja" environment="uat" />);
  const part = within(await screen.findByRole("region", { name: en["overview.attention"] }));
  const what = [text("apply.program", { name: "docs" }), text("apply.schedule.out", { name: "cleanup" }), text("apply.database.in", { name: "web" })].join(", ");
  expect(part.getByText(text("apply.differs", { what }))).toBeTruthy();
  expect(part.getByRole("link", { name: en["apply"] }).getAttribute("href")).toBe(applyPath("loja", "uat"));
});

test("an environment that is as the file says says nothing, and one that was not compared says why", async () => {
  service({ body: { has: { box: has.box, changes: [] } } });
  shown(<Environment project="loja" environment="uat" />);
  await screen.findByText(has.box);
  expect(screen.queryByRole("link", { name: en["apply"] })).toBeNull();
  cleanup();
  service({ status: 424, body: { detail: "the vendor did not answer" } });
  shown(<Environment project="loja" environment="uat" />);
  expect(await screen.findByText(text("apply.unread", { why: "the vendor did not answer" }))).toBeTruthy();
  expect(screen.queryByRole("link", { name: en["apply"] })).toBeNull();
});

test("what was shown is what starts", async () => {
  const sent = service();
  const leave = vi.fn();
  shown(<ApplyChange project="loja" environment="uat" connections={connections} leave={leave} />);
  fireEvent.click(await screen.findByRole("button", { name: en["automation.start"] }));
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(sent.at(-1)).toEqual({ url: TASKS_API, body: JSON.stringify({ kind: "apply change", input: { ...at, has } }) });
});

test("a cost is seen before the start", async () => {
  service(undefined, { ...plan, before: [{ what: "Schedule it", where: "Google Cloud", cost: "US$0.10 a month" }], cost: "US$0.10 a month" });
  shown(<ApplyChange project="loja" environment="uat" connections={connections} />);
  const button = (await screen.findByRole("button", { name: en["automation.start"] })) as HTMLButtonElement;
  expect(button.disabled).toBe(true);
  fireEvent.click(screen.getByRole("switch", { name: new RegExp(en["initialize.seen"]) }));
  expect(button.disabled).toBe(false);
});

test("with nothing to apply there is no start", async () => {
  service({ body: { has: { box: has.box, changes: [] } } });
  shown(<ApplyChange project="loja" environment="uat" connections={connections} />);
  expect(await screen.findByText(text("apply.nothing", { environment: "uat" }))).toBeTruthy();
  expect(screen.queryByRole("button", { name: en["automation.start"] })).toBeNull();
  cleanup();
  service({ body: { has: { changes: [] } } });
  shown(<ApplyChange project="loja" environment="uat" connections={connections} />);
  expect(await screen.findByText(text("apply.absent", { environment: "uat" }))).toBeTruthy();
});

test("what leaves is said under the plan only when something leaves", async () => {
  service();
  shown(<ApplyChange project="loja" environment="uat" connections={connections} />);
  await screen.findByRole("button", { name: en["automation.start"] });
  expect(screen.getByText(en["apply.not"])).toBeTruthy();
  cleanup();
  service({ body: { has: { ...has, changes: has.changes.filter((c) => c.after || c.what === "program") } } });
  shown(<ApplyChange project="loja" environment="uat" connections={connections} />);
  await screen.findByRole("button", { name: en["automation.start"] });
  expect(screen.queryByText(en["apply.not"])).toBeNull();
});

test("the clean alias is told in its own words, and is of no component", async () => {
  service({ body: { has: { ...has, changes: [{ what: "alias", component: "", after: "uat" }] } } });
  shown(<Environment project="loja" environment="uat" />);
  expect(await screen.findByText(text("apply.differs", { what: en["apply.alias.in"] }))).toBeTruthy();
  cleanup();
  service({ body: { has: { ...has, changes: [{ what: "alias", component: "", now: "uat" }] } } });
  shown(<Environment project="loja" environment="uat" />);
  expect(await screen.findByText(text("apply.differs", { what: en["apply.alias.out"] }))).toBeTruthy();
});
