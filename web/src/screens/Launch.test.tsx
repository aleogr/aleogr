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

// What the cloud has: uat with its versions, and prd as each test says.
const image = (name: string) => `us-central1-docker.pkg.dev/aleogr-dev-loja-a4d2/loja/${name}@sha256:${"a".repeat(64)}`;
const program = (name: string, version: string, fields: Record<string, unknown>) => ({
  name,
  resources: [{ name: `loja-${name}`, kind: name === "cleanup" ? "job" : "service", status: "fine", managed: true, fields: version ? { ...fields, versionName: version } : fields }],
});
const running = (version = "9f8e7d6") => ["web", "help", "cleanup"].map((n) => program(n, version, { version: image(n) }));
const sample = () => ["web", "help", "cleanup"].map((n) => program(n, "", { version: "us-docker.pkg.dev/cloudrun/container/hello" }));
const inCloud = (components: unknown[] | null) => ({
  [CLOUD_API]: () => ({
    body: {
      projects: [
        {
          name: "loja",
          environments: [
            { name: "uat", box: { id: "aleogr-uat-loja-b5e3" }, components: running() },
            ...(components ? [{ name: "prd", box: { id: "aleogr-prd-loja-c6f4" }, components }] : []),
          ],
        },
      ],
    },
  }),
});
const parts = async () => within(await screen.findByRole("table", { name: en["launch.parts"] })).getAllByRole("row").slice(1);

test("with prd in the file the screen shows the five parts, and the second is the one to do", async () => {
  launch([dev, uat, prd], inCloud(null));
  await screen.findByRole("link", { name: en["environment.initialize"] });
  const rows = await parts();
  expect(rows).toHaveLength(5);
  expect(rows[0].textContent).toContain(en["launch.done"]);
  expect(rows[1].textContent).toContain(en["launch.ready"]);
  expect(within(rows[1]).getByRole("link").getAttribute("href")).toBe("/console/projects/loja/prd/initialize");
  expect(rows[2].textContent).toContain(text("launch.part.3", { from: "uat" }));
  expect(rows[2].textContent).toContain(en["launch.waits"]);
  expect(within(rows[2]).getByRole("button")).toHaveProperty("disabled", true);
  expect(rows[3].textContent).toContain(text("launch.part.4", { domain: "loja.com.br" }));
  expect(screen.queryByLabelText(en["launch.domain"])).toBeNull();
  expect(screen.queryByRole("button", { name: en["automation.start"] })).toBeNull();
});

test("a box that misses a service is not done: what is missing is made", async () => {
  launch([dev, uat, prd], inCloud(sample().slice(1)));
  await screen.findByRole("link", { name: en["environment.initialize"] });
  const rows = await parts();
  expect(rows[1].textContent).toContain(en["launch.partial"]);
  expect(rows[2].textContent).toContain(en["launch.waits"]);
});

test("with the box made, the first version is the one to promote", async () => {
  launch([dev, uat, prd], inCloud(sample()));
  const go = await screen.findByRole("link", { name: text("promote.title", { from: "uat" }) });
  expect(go.getAttribute("href")).toBe("/console/projects/loja/prd?promote");
  const rows = await parts();
  expect(rows[1].textContent).toContain(en["launch.done"]);
  expect(rows[2].textContent).toContain(en["launch.ready"]);
});

const doorsAre = (doors: unknown[]) => ({ [DOORS_API]: () => ({ body: { doors, lists: [] } }) });
const atDomain = { address: "loja.com.br", name: "aleogr-prd-loja", project: "loja", environment: "prd", closed: true, own: true };

test("with a version running, the address is the one to make", async () => {
  launch([dev, uat, prd], { ...inCloud(running()), ...doorsAre([]) });
  await screen.findByText(text("launch.done.version", { version: "9f8e7d6" }));
  const go = await screen.findByRole("link", { name: en["launch.address"] });
  expect(go.getAttribute("href")).toBe("/console/launch/loja/address");
  const rows = await parts();
  expect(rows[3].textContent).toContain(en["launch.ready"]);
  expect(rows[4].textContent).toContain(en["launch.waits"]);
  expect(screen.queryByRole("link", { name: en["environment.initialize"] })).toBeNull();
});

test("with the address made and closed, the part says so and leads to the guest list", async () => {
  launch([dev, uat, prd], { ...inCloud(running()), ...doorsAre([atDomain]) });
  expect((await screen.findByRole("link", { name: en["launch.guests"] })).getAttribute("href")).toBe("/console/projects/loja/prd");
  const rows = await parts();
  expect(rows[3].textContent).toContain(en["launch.done.closed"]);
  expect(rows[4].textContent).toContain(en["launch.ready"]);
  expect(within(rows[4]).getByRole("link", { name: en["launch.open"] }).getAttribute("href")).toBe("/console/projects/loja/prd/open");
  expect(screen.queryByRole("link", { name: en["launch.address"] })).toBeNull();
});

test("open to anyone, every part is done and none has a button", async () => {
  launch([dev, uat, prd], { ...inCloud(running()), ...doorsAre([{ ...atDomain, closed: false }]) });
  expect(await screen.findByText(text("launch.done.open", { domain: "loja.com.br" }))).toBeTruthy();
  for (const row of await parts()) {
    expect(within(row).queryByRole("link")).toBeNull();
    expect(within(row).queryByRole("button")).toBeNull();
  }
});

test("with the doors not read, the fourth part says why and has no button to press", async () => {
  launch([dev, uat, prd], { ...inCloud(running()), [DOORS_API]: () => ({ status: 424, body: { error: "unavailable" } }) });
  await screen.findByText(text("launch.done.version", { version: "9f8e7d6" }));
  const rows = await parts();
  expect(rows[3].textContent).toContain(text("overview.unread.failed", { vendor: en["connections.vendor.cloudflare"] }));
  expect(within(rows[3]).getByRole("button")).toHaveProperty("disabled", true);
});

test("a database of its own is not made yet: the second part says so and has no button to press", async () => {
  launch([dev, uat, { ...prd, database: { instance: "own" } }], {
    ...inCloud(null),
    [PROJECTS_API]: () => {
      const all = projects([dev, uat, { ...prd, database: { instance: "own" } }]);
      const content = all.projects[0].file.content as unknown as Record<string, unknown>;
      content.database = { provider: "gcp-cloud-sql" };
      content.components = [{ name: "web", kind: "service", database: "project" }];
      return { body: all };
    },
  });
  expect(await screen.findByText(en["launch.noDatabase"])).toBeTruthy();
  expect(screen.queryByRole("link", { name: en["environment.initialize"] })).toBeNull();
});
