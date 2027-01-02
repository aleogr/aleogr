import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { DOMAINS_API, Launch, launchAsked, launchPath } from "./Launch";
import { type Connection } from "./Connections";
import { CLOUD_API, DOORS_API, PROJECTS_API } from "./Overview";

beforeEach(() => window.sessionStorage.clear());
afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) =>
  en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));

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

const github: Connection = { family: "repository", vendor: "github", status: "connected", account: "example-org", access: "read", raise: "vendor" };
const dev = { name: "dev", versions: { source: "latest" }, access: "closed", tenants: [] };
const uat = { name: "uat", versions: { source: "promoted", from: "dev", confirm: false }, access: "closed", tenants: [] };
const prd = {
  name: "prd",
  versions: { source: "promoted", from: "uat", confirm: true },
  access: "open",
  instances: 1,
  address: { kind: "own", domain: "loja.com.br", dns: { provider: "cloudflare" } },
  tenants: [],
};
const projects = (environments: unknown[]) => ({
  projects: [
    {
      repository: { owner: "example-org", name: "loja", link: "https://github.example/example-org/loja" },
      file: {
        found: true,
        valid: true,
        content: {
          name: "loja",
          displayName: "Loja do Bairro",
          database: null,
          components: [
            { name: "web", kind: "service" },
            { name: "help", kind: "static" },
            { name: "cleanup", kind: "job" },
          ],
          environments,
        },
      },
    },
  ],
});
const domains = { domains: [{ name: "acme.com.br", active: false }, { name: "loja.com.br", active: true }] };
const plan = {
  name: "Launch: prd in the project file",
  before: [{ what: "Write the environment prd in the project file", where: "GitHub · example-org/loja, a new branch" }],
  monthly: [
    { what: "Service web: sleeps with no visits", where: "", cost: "US$0.00, within the free amounts", worst: "About US$65" },
    { what: "Total", where: "", cost: "US$0.00", worst: "About US$65, plus what is sent" },
  ],
  costNote: "Prices read on a day",
  steps: ["a", "b", "c", "d"],
  needs: [{ vendor: "github", write: true }],
};
function launch(environments: unknown[], answers: Parameters<typeof service>[0] = {}) {
  const calls = service({
    [PROJECTS_API]: () => ({ body: projects(environments) }),
    [DOMAINS_API]: () => ({ body: domains }),
    [CLOUD_API]: () => ({ body: {} }),
    [DOORS_API]: () => ({ body: {} }),
    "POST /api/tasks/plan": () => ({ body: plan }),
    "POST /api/tasks": () => ({ status: 201, body: { id: "t1" } }),
    ...answers,
  });
  const leave = vi.fn();
  render(
    <I18nProvider>
      <Launch project="loja" connections={[github]} leave={leave} />
    </I18nProvider>,
  );
  return { calls, leave };
}
const choose = async (label: string, value: string) => fireEvent.change(await screen.findByLabelText(label), { target: { value } });

test("the address of the screen names the project", () => {
  expect(launchAsked(launchPath("loja"))).toBe("loja");
  expect(launchAsked("/console/launch/loja/prd")).toBeNull();
});

test("the first part asks for the domain and where versions come from, shows the cost, and starts only after it was seen", async () => {
  const { calls, leave } = launch([dev, uat]);
  const domain = (await screen.findByLabelText(en["launch.domain"])) as HTMLSelectElement;
  // One the vendor does not answer for yet is told, and cannot be chosen.
  await waitFor(() => expect(within(domain).getByRole("option", { name: text("launch.domain.pending", { domain: "acme.com.br" }) })).toHaveProperty("disabled", true));
  expect(screen.queryByRole("button", { name: en["automation.start"] })).toBeNull();
  await choose(en["launch.domain"], "loja.com.br");
  await choose(en["new.versions.fromWhich"], "uat");
  const start = (await screen.findByRole("button", { name: en["automation.start"] })) as HTMLButtonElement;
  expect(start.disabled).toBe(true);
  const cost = within(screen.getByRole("region", { name: en["launch.cost"] }));
  expect(cost.getByText("About US$65, plus what is sent")).toBeTruthy();
  expect(cost.getByText("Prices read on a day.")).toBeTruthy();
  fireEvent.click(screen.getByRole("switch", { name: new RegExp("^" + en["launch.seen"]) }));
  fireEvent.click(start);
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(JSON.parse(calls.find((c) => c.method === "POST" && c.url === "/api/tasks")!.body!)).toEqual({
    kind: "launch",
    input: { owner: "example-org", name: "loja", project: "loja", region: "us-central1", from: "uat", domain: "loja.com.br", instances: 1, services: ["web", "help"], database: false },
  });
});

test("another choice is another cost: it has to be seen again", async () => {
  launch([dev, uat]);
  await choose(en["launch.domain"], "loja.com.br");
  await choose(en["new.versions.fromWhich"], "uat");
  const seen = () => screen.getByRole("switch", { name: new RegExp("^" + en["launch.seen"]) });
  await screen.findByRole("button", { name: en["automation.start"] });
  fireEvent.click(seen());
  expect((seen() as HTMLInputElement).checked).toBe(true);
  await choose(en["launch.instances"], "3");
  await screen.findByRole("button", { name: en["automation.start"] });
  expect((seen() as HTMLInputElement).checked).toBe(false);
});

test("receiving from an environment that always runs the newest version warns", async () => {
  launch([dev, uat]);
  await choose(en["new.versions.fromWhich"], "dev");
  expect(screen.getByText(text("launch.nothingBetween", { from: "dev" }))).toBeTruthy();
  await choose(en["new.versions.fromWhich"], "uat");
  expect(screen.queryByText(text("launch.nothingBetween", { from: "dev" }))).toBeNull();
});

test("with no domain to choose the screen says what to do", async () => {
  launch([dev], { [DOMAINS_API]: () => ({ body: { domains: [] } }) });
  expect(await screen.findByText(en["launch.domain.none"])).toBeTruthy();
});

test("an access that may not list the domains is told apart", async () => {
  launch([dev], { [DOMAINS_API]: () => ({ status: 403, body: { error: "refused" } }) });
  expect(await screen.findByText(en["launch.domain.refused"])).toBeTruthy();
});

test("with prd in the file the screen shows the five parts and where the launch is", async () => {
  launch([dev, uat, prd]);
  const table = await screen.findByRole("table", { name: en["launch.parts"] });
  const rows = within(table).getAllByRole("row").slice(1);
  expect(rows).toHaveLength(5);
  expect(rows[0].textContent).toContain(en["launch.done"]);
  expect(rows[1].textContent).toContain(en["launch.notYet"]);
  expect(rows[2].textContent).toContain(text("launch.part.3", { from: "uat" }));
  expect(rows[3].textContent).toContain(text("launch.part.4", { domain: "loja.com.br" }));
  expect(screen.queryByLabelText(en["launch.domain"])).toBeNull();
  expect(screen.queryByRole("button", { name: en["automation.start"] })).toBeNull();
});
