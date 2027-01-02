import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import type { Connection } from "./Connections";
import { CLOSE_KEY, CloseAddress, OPEN_KEY, OpenAddress, closeAsked, closePath, openAsked, openPath, openingApi } from "./OpenAddress";
import { DOORS_API, PROJECTS_API } from "./Overview";
import { TASKS_API, TASKS_PLAN_API } from "./starting";

beforeEach(() => window.sessionStorage.clear());
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) => en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));
const prd = { name: "prd", region: "us-central1", versions: { source: "promoted", from: "uat" }, access: "open", instances: 1, address: { kind: "own", domain: "loja.com.br" }, tenants: [] };
const projects = (environments: unknown[]) => ({
  projects: [
    {
      repository: { owner: "example-org", name: "loja-repo", link: "" },
      file: {
        found: true,
        valid: true,
        content: {
          name: "loja",
          displayName: "Loja",
          components: [
            { name: "web", kind: "service", address: "main" },
            { name: "help", kind: "static", address: "path" },
            { name: "worker", kind: "service", address: "none" },
            { name: "cleanup", kind: "job" },
          ],
          environments,
        },
      },
    },
  ],
});
const has = { guests: 2, records: 6 };
const plan = {
  name: "Open to everyone",
  before: [{ what: "Who opens loja.com.br", where: "Cloudflare", now: "2 guests", after: "Anyone" }],
  stays: [{ what: "The other records of loja.com.br: 6", where: "Cloudflare" }],
  monthly: [
    { what: "Service web: sleeps", where: "", cost: "US$0.00, within the free amounts", worst: "About US$65" },
    { what: "Total", where: "", cost: "US$0.00", worst: "About US$65, plus" },
  ],
  costNote: "Prices of the vendor's list",
  steps: ["a"],
  needs: [{ vendor: "gcp", write: true }],
};
const connections = [{ vendor: "gcp", status: "connected", access: "read" }] as Connection[];
const door = (closed: boolean) => ({ address: "loja.com.br", name: "aleogr-prd-loja", project: "loja", environment: "prd", closed, own: true });
const away = { address: "loja.aleogr.dev", name: "aleogr-prd-loja", project: "loja", environment: "prd", closed: false, to: "loja.com.br" };
const wanted = {
  kind: "open environment",
  input: {
    owner: "example-org",
    name: "loja-repo",
    project: "loja",
    environment: "prd",
    domain: "loja.com.br",
    door: { web: "main", help: "path" },
    services: ["web", "help", "worker"],
    instances: 1,
    has,
  },
};

function service(environments: unknown[], doors: unknown[], more: Record<string, { status: number; body: unknown }> = {}) {
  const sent: { url: string; body: string }[] = [];
  const answers: Record<string, { status: number; body: unknown }> = {
    [PROJECTS_API]: { status: 200, body: projects(environments) },
    [DOORS_API]: { status: 200, body: { doors } },
    [openingApi("loja", "prd", "loja.com.br")]: { status: 200, body: { has } },
    [TASKS_PLAN_API]: { status: 200, body: plan },
    [TASKS_API]: { status: 201, body: { id: "t1" } },
    ...more,
  };
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    if (init?.method === "POST") sent.push({ url, body: String(init.body) });
    const a = answers[url] ?? { status: 500, body: {} };
    return Promise.resolve(new Response(JSON.stringify(a.body), { status: a.status }));
  });
  return sent;
}
const draw = (Page: typeof OpenAddress, search = "") => {
  const leave = vi.fn();
  render(
    <I18nProvider>
      <Page project="loja" environment="prd" connections={connections} search={search} leave={leave} />
    </I18nProvider>,
  );
  return leave;
};

test("each page is asked for under its environment", () => {
  expect(openPath("loja", "prd")).toBe("/console/projects/loja/prd/open");
  expect(openAsked("/console/projects/loja/prd/open")).toEqual({ project: "loja", environment: "prd" });
  expect(openAsked("/console/projects/loja/prd")).toBeNull();
  expect(closeAsked(closePath("loja", "prd"))).toEqual({ project: "loja", environment: "prd" });
});

test("opening says what changes and what stays, and waits for the cost to be seen and the domain typed", async () => {
  const sent = service([prd], [door(true)]);
  const leave = draw(OpenAddress);
  const changes = within((await screen.findByRole("heading", { name: en["change.what"] })).closest("section")!);
  expect(changes.getAllByRole("row")[1].textContent).toBe("Who opens loja.com.br2 guestsAnyone");
  const same = within(screen.getByRole("heading", { name: en["open.same"] }).closest("section")!);
  expect(same.getByText("The other records of loja.com.br: 6")).toBeTruthy();
  expect(screen.queryByText(en["remove.goes"])).toBeNull();
  expect(screen.getByRole("region", { name: en["launch.cost"] }).textContent).toContain("About US$65");
  expect(screen.getByText(text("open.back", { name: "prd" }))).toBeTruthy();

  const go = screen.getByRole("button", { name: en["launch.open"] });
  expect(go).toHaveProperty("disabled", true);
  fireEvent.change(screen.getByLabelText(text("remove.type", { name: "loja.com.br" })), { target: { value: "loja.com.br" } });
  expect(go).toHaveProperty("disabled", true);
  fireEvent.click(screen.getByRole("switch", { name: new RegExp(en["launch.seen"]) }));
  expect(go).toHaveProperty("disabled", false);
  fireEvent.change(screen.getByLabelText(text("remove.type", { name: "loja.com.br" })), { target: { value: "loja.com" } });
  expect(go).toHaveProperty("disabled", true);
  fireEvent.change(screen.getByLabelText(text("remove.type", { name: "loja.com.br" })), { target: { value: "loja.com.br" } });
  fireEvent.click(go);
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(JSON.parse(sent.at(-1)!.body)).toEqual(wanted);
});

test("an address that is open, or not made, has nothing to open", async () => {
  service([prd], [door(false)]);
  draw(OpenAddress);
  expect(await screen.findByText(text("open.already", { domain: "loja.com.br" }))).toBeTruthy();
  cleanup();
  service([prd], []);
  draw(OpenAddress);
  expect(await screen.findByText(text("open.notMade", { domain: "loja.com.br" }))).toBeTruthy();
  cleanup();
  service([{ ...prd, address: { kind: "console" }, access: "closed" }], []);
  draw(OpenAddress);
  expect(await screen.findByText(en["open.none"])).toBeTruthy();
  expect(screen.queryByRole("button", { name: en["launch.open"] })).toBeNull();
});

test("what is at the address, when it is not read, is said and nothing starts", async () => {
  service([prd], [door(true)], { [openingApi("loja", "prd", "loja.com.br")]: { status: 424, body: { error: "unavailable", detail: "the vendor did not answer" } } });
  draw(OpenAddress);
  expect((await screen.findByRole("alert")).textContent).toContain("the vendor did not answer");
  expect(screen.queryByRole("button", { name: en["launch.open"] })).toBeNull();
});

test("closing says what changes and starts with one button, with no cost", async () => {
  const sent = service([prd], [door(false), away], {
    [TASKS_PLAN_API]: { status: 200, body: { ...plan, monthly: undefined, costNote: undefined, cost: "No cost", before: [{ what: "Who opens loja.com.br", where: "Cloudflare", now: "Anyone", after: "Only who is on its guest list" }] } },
  });
  const leave = draw(CloseAddress);
  expect(await screen.findByText("Only who is on its guest list")).toBeTruthy();
  expect(screen.getByText("No cost.")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: text("close.title", { name: "prd" }) }));
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(JSON.parse(sent.at(-1)!.body)).toEqual({
    kind: "close environment",
    input: { owner: "example-org", name: "loja-repo", project: "loja", environment: "prd", domain: "loja.com.br", alias: true },
  });
});

test("an address that is closed already has nothing to close", async () => {
  service([prd], [door(true)]);
  draw(CloseAddress);
  expect(await screen.findByText(text("close.already", { name: "prd" }))).toBeTruthy();
});

test("what was asked is kept on the way to the vendor and back", async () => {
  for (const [Page, key, at] of [
    [OpenAddress, OPEN_KEY, openPath("loja", "prd")],
    [CloseAddress, CLOSE_KEY, closePath("loja", "prd")],
  ] as const) {
    service([prd], [door(Page === OpenAddress)], { [TASKS_API]: { status: 409, body: { error: "needs write" } } });
    const leave = draw(Page);
    if (Page === OpenAddress) {
      fireEvent.click(await screen.findByRole("switch", { name: new RegExp(en["launch.seen"]) }));
      fireEvent.change(screen.getByLabelText(text("remove.type", { name: "loja.com.br" })), { target: { value: "loja.com.br" } });
    }
    fireEvent.click(await screen.findByRole("button", { name: Page === OpenAddress ? en["launch.open"] : text("close.title", { name: "prd" }) }));
    await waitFor(() => expect(leave).toHaveBeenCalledWith(expect.stringContaining(encodeURIComponent(at))));
    expect(window.sessionStorage.getItem(key)).toBeTruthy();
    cleanup();
  }
});
