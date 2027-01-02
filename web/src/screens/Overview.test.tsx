import { afterEach, expect, test, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { CONNECTIONS_PATH, type Connection } from "./Connections";
import { COSTS_API, COSTS_PATH, type CostsAnswer } from "./Costs";
import { CLOUD_API, DOORS_API, Overview, PROJECTS_API, environmentPath, joined, type CloudAnswer, type ProjectsAnswer } from "./Overview";

afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) =>
  en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));

// The parts of docs/project.example.json the screen reads. The file itself
// is outside web/, and the container builds web/ alone.
const example = {
  version: 1,
  name: "loja",
  displayName: "Loja do Bairro",
  test: false,
  environments: [
    { name: "dev", database: { instance: "shared" }, access: "closed", address: { kind: "aleogr" }, tenants: [] },
    { name: "uat", database: { instance: "shared" }, access: "closed", address: { kind: "aleogr" }, tenants: [{ name: "acme" }] },
    { name: "prd", database: { instance: "own" }, access: "open", address: { kind: "own", domain: "loja.com.br" }, tenants: [{ name: "acme" }] },
  ],
};

const connected: Connection[] = [
  { family: "repository", vendor: "github", status: "connected" },
  { family: "cloud", vendor: "gcp", status: "connected" },
  { family: "dns", vendor: "cloudflare", status: "connected" },
];
const repository = (name: string) => ({ name, owner: "example-org", link: `https://github.example/example-org/${name}` });
const file = (content: unknown, valid = true) => ({
  found: true,
  valid,
  problems: valid ? [] : [{ where: "version", what: "must be 1" }, { where: "", what: "name is missing" }],
  link: "https://github.example/file",
  content,
});

// Loja do Bairro: dev, uat and prd in the file. A test project beside it.
const projects: ProjectsAnswer = {
  projects: [
    { repository: repository("loja"), file: file(example) },
    {
      repository: repository("ensaio"),
      file: file({ ...example, name: "ensaio", displayName: "Ensaio", test: true, environments: [example.environments[0]] }),
    },
  ],
  notRead: [],
  withoutFile: 4,
};
// Every program runs the image of version 1.4.0, unless the test says another.
const resource = (name: string, status = "fine", version = "1.4.0") => ({
  id: name,
  kind: "service",
  name,
  status,
  fields: { version: `registry.example/loja/${name}:${version}` },
});
const some = (count: number, status = "fine") => Array.from({ length: count }, (_, i) => resource(`r${i}`, status));
const environment = (name: string, resources: number, notManaged = 0) => ({
  name,
  box: { id: `aleogr-${name}-loja-b7c1` },
  components: [{ name: "web", resources: some(resources - 1) }],
  shared: [resource("database")],
  tenants: [] as { name: string; resources: ReturnType<typeof some> }[],
  notManaged: some(notManaged),
});
// In the cloud: dev and uat of loja (prd is missing), and old, which the file does not have.
const cloud: CloudAnswer = {
  projects: [
    { name: "loja", environments: [environment("dev", 5, 2), environment("old", 1), environment("uat", 3)] },
    { name: "ensaio", environments: [{ ...environment("dev", 2), box: { id: "aleogr-dev-ensaio-a1b2" } }] },
  ],
  mislabelled: [],
  notManaged: [{ box: { id: "by-hand" }, resources: some(3) }, { box: { id: "other-hand" }, resources: [] }],
};
const brl = (net: number) => [{ currency: "BRL", gross: net, credits: 0, net }];
const costs: CostsAnswer = {
  able: true,
  from: "2026-01-01T00:00:00Z",
  to: "2026-02-01T00:00:00Z",
  countedUntil: "2026-01-14T10:00:00Z",
  projects: [{ name: "loja", environments: [{ name: "dev", box: "aleogr-dev-loja-b7c1", costs: brl(1_500_000) }], total: brl(1_500_000) }],
  platform: [],
  mislabelled: [],
  notManaged: [],
  other: [],
  total: brl(7_250_000),
};

type Said = { status?: number; body?: unknown };
function service(said: Record<string, Said>) {
  const calls: string[] = [];
  vi.stubGlobal("fetch", (url: string) => {
    calls.push(url);
    const { status = 200, body = {} } = said[url] ?? {};
    return Promise.resolve({ ok: status === 200, status, json: () => Promise.resolve(body) });
  });
  return calls;
}
const openDoor = { doors: [{ address: "loja.com.br", name: "aleogr-prd-loja", project: "loja", environment: "prd", closed: false }] };
const everything = { [DOORS_API]: { body: openDoor }, [PROJECTS_API]: { body: projects }, [CLOUD_API]: { body: cloud }, [COSTS_API]: { body: costs } };

function open(connections: Connection[] | null = connected) {
  render(
    <I18nProvider>
      <Overview connections={connections} />
    </I18nProvider>,
  );
}
const part = (name: string) => within(screen.getByRole("region", { name }));
const projectBlock = async (name: string) => within((await screen.findByRole("heading", { name, level: 3 })).closest("details")!);
// The cards of the environments of a project, in order, and what one says
// under a name.
const cards = (block: ReturnType<typeof within>) => within(block.getByRole("list", { name: /^Environments of / })).getAllByRole("listitem").filter((li) => within(li).queryByRole("heading", { level: 4 }));
const said = (card: HTMLElement, name: string) => within(card).getByText(name, { selector: "dt" }).nextElementSibling as HTMLElement;
const statusOf = (card: HTMLElement) => within(card).getByLabelText(en["overview.column.status"]);
// The six things a card says, in the order the table had them.
const all = (card: HTMLElement) => [
  statusOf(card).textContent,
  ...["version", "tenants", "address", "database", "cost"].map((k) => said(card, en[`overview.column.${k}` as keyof typeof en]).textContent),
];

test("every project found is listed with its environments, in the order of the file", async () => {
  service(everything);
  open();
  const loja = await projectBlock("Loja do Bairro");
  const rows = cards(loja);
  expect(rows.map((r) => within(r).getByRole("heading", { level: 4 }).textContent)).toEqual(["dev", "uat", "prd", "old"]);
  // The way to one more is always there, after the last card.
  expect(loja.getByRole("link", { name: `+ ${en["project.add"]}` }).getAttribute("href")).toBe("/console/add-environment/loja");
  // One card per environment and no table: nothing scrolls sideways.
  expect(loja.queryByRole("table")).toBeNull();
  const cells = all;
  expect(cells(rows[0])).toEqual([
    text("status.summary.fine", { fine: 5, total: 5 }),
    "1.4.0",
    "0",
    "loja-dev.aleogr.dev",
    en["overview.database.shared"],
    "R$1.50",
  ]);
  expect(cells(rows[1])).toEqual([text("status.summary.fine", { fine: 3, total: 3 }), "1.4.0", "1", "loja-uat.aleogr.dev", en["overview.database.shared"], "R$0.00"]);
  // prd is in the file and not in the cloud; its address is its own domain.
  expect(cells(rows[2])).toEqual([en["overview.status.absent"], "", "1", "loja.com.br", en["overview.database.own"], "R$0.00"]);
  // old is in the cloud and not in the file: nothing is known but that.
  expect(cells(rows[3])[0]).toBe(text("status.summary.fine", { fine: 1, total: 1 }) + en["overview.status.notInFile"]);
  expect(cells(rows[3])[2]).toBe(en["overview.unknown"]);
  expect(cells(rows[3]).slice(3, 5)).toEqual(Array(2).fill(en["overview.unknown"]));
});

test("the header of a project says its short name, its phase, its repository and whether the file is valid", async () => {
  service(everything);
  open();
  const loja = await projectBlock("Loja do Bairro");
  expect(loja.getByText("loja")).toBeTruthy();
  // prd is open on its own domain.
  expect(loja.getByText(en["overview.phase.launched"])).toBeTruthy();
  expect(loja.getByText(text("overview.environments.inCloud", { count: 4, present: 3 }))).toBeTruthy();
  expect(loja.getByRole("link", { name: "example-org/loja" }).getAttribute("href")).toBe("https://github.example/example-org/loja");
  expect(loja.getByText(en["overview.file.valid"], { exact: false })).toBeTruthy();
  expect((await projectBlock("Ensaio")).getByText(en["overview.phase.incubation"])).toBeTruthy();
});

test("test projects are apart and below, and the part is absent when there are none", async () => {
  service(everything);
  open();
  await projectBlock("Ensaio");
  expect(part(en["overview.tests"]).getAllByRole("heading", { level: 3 }).map((h) => h.textContent)).toEqual(["Ensaio"]);
  expect(part(en["overview.projects"]).getAllByRole("heading", { level: 3 }).map((h) => h.textContent)).toEqual(["Loja do Bairro"]);
});

test("without a test project there is no part for them", async () => {
  service({ ...everything, [PROJECTS_API]: { body: { ...projects, projects: [projects.projects![0]] } } });
  open();
  await projectBlock("Loja do Bairro");
  expect(screen.queryByRole("region", { name: en["overview.tests"] })).toBeNull();
});

test("the summary line has four items, each a link to its place", async () => {
  service(everything);
  open();
  await projectBlock("Loja do Bairro");
  const items = within(screen.getByRole("list", { name: en["overview.summary"] })).getAllByRole("link");
  expect(items.map((a) => a.getAttribute("href"))).toEqual([CONNECTIONS_PATH, "/console/platform", "/console/not-managed", COSTS_PATH]);
  expect(items[0].textContent).toContain(text("connections.count", { connected: 3, total: 3 }));
  expect(items[1].textContent).toContain(en["overview.platform.none"]);
  // Two boxes made outside; their three resources and the two loose ones in dev.
  expect(items[2].textContent).toContain(text("overview.notManaged.count", { boxes: 2, resources: 5 }));
  expect(items[3].textContent).toContain("R$7.25");
  expect(items[3].textContent).toContain("counted up to");
});

test("a shared platform in the cloud is not a project, and the summary says it was created", async () => {
  service({ ...everything, [CLOUD_API]: { body: { ...cloud, projects: [...cloud.projects!, { name: "shared", environments: [{ name: "", box: { id: "aleogr-shared-k7m2" } }] }] } } });
  open();
  await projectBlock("Loja do Bairro");
  expect(screen.getByRole("link", { name: new RegExp(en["overview.platform.created"]) })).toBeTruthy();
  expect(screen.getAllByRole("heading", { level: 3 }).map((h) => h.textContent)).toEqual(["Loja do Bairro", "Ensaio"]);
});

test("what needs attention is listed, one line each", async () => {
  service({
    ...everything,
    [PROJECTS_API]: {
      body: {
        projects: [...projects.projects!, { repository: repository("broken"), file: file({ version: 2 }, false) }],
        notRead: [{ repository: repository("hidden"), kind: "vendor unavailable", why: "500" }],
      },
    },
    [CLOUD_API]: { body: { ...cloud, projects: [...cloud.projects!, { name: "orphan", environments: [environment("dev", 1)] }] } },
  });
  open([connected[0], connected[1], { family: "dns", vendor: "cloudflare", status: "not configured" }]);
  await projectBlock("Loja do Bairro");
  const lines = part(en["overview.attention"]).getAllByRole("listitem").map((l) => l.textContent);
  expect(lines).toEqual([
    text("overview.attention.connection", { vendor: "Cloudflare", status: en["connections.status.not configured"] }),
    text("overview.attention.fileUnread", { repository: "example-org/hidden" }),
    text("overview.attention.invalid", { project: "broken" }),
    text("overview.attention.notInCloud", { environment: "prd", project: "Loja do Bairro" }),
    text("overview.attention.notInFile", { environment: "old", project: "Loja do Bairro" }),
    text("overview.attention.noRepository", { project: "orphan" }),
  ]);
  // The invalid file leads to the file; the connection to Connections.
  expect(part(en["overview.attention"]).getByRole("link", { name: lines[2]! }).getAttribute("href")).toBe("https://github.example/file");
  expect(part(en["overview.attention"]).getByRole("link", { name: lines[0]! }).getAttribute("href")).toBe(CONNECTIONS_PATH);
  // The invalid project still shows, by the name of its repository.
  expect((await projectBlock("broken")).getByText(text("overview.file.invalid", { count: 2 }), { exact: false })).toBeTruthy();
  expect((await projectBlock("orphan")).getByText(en["overview.repository.none"], { exact: false })).toBeTruthy();
});

test("with nothing to show the attention part is a single line", async () => {
  service({
    [PROJECTS_API]: { body: { projects: [], notRead: [], withoutFile: 7 } },
    [CLOUD_API]: { body: { projects: [], mislabelled: [], notManaged: [] } },
    [COSTS_API]: { body: { ...costs, projects: [], total: [] } },
  });
  open();
  expect(await part(en["overview.attention"]).findByText(en["overview.attention.none"])).toBeTruthy();
  // No projects: the dashed block that creates one takes the place of the sentence; the summary stays.
  expect(part(en["overview.projects"]).getByRole("link", { name: new RegExp(en["overview.new"]) }).getAttribute("href")).toBe("/console/new");
  expect(within(screen.getByRole("list", { name: en["overview.summary"] })).getAllByRole("link").length).toBe(4);
  expect(screen.getByText(text("overview.notManaged.count", { boxes: 0, resources: 0 }))).toBeTruthy();
});

test("without GitHub the projects are not read, and the screen says why and where to go", async () => {
  service({ ...everything, [PROJECTS_API]: { status: 409, body: { error: "not connected" } } });
  open([{ ...connected[0], status: "not connected" }, connected[1], connected[2]]);
  const said = await part(en["overview.projects"]).findByRole("alert");
  expect(said.textContent).toContain(text("overview.unread.not connected", { vendor: "GitHub" }));
  expect(within(said).getByRole("link", { name: en["frame.warning.link"] }).getAttribute("href")).toBe(CONNECTIONS_PATH);
  expect(screen.queryByRole("heading", { level: 3 })).toBeNull();
  expect(part(en["overview.attention"]).getAllByRole("listitem").map((l) => l.textContent)).toEqual([
    text("overview.attention.connection", { vendor: "GitHub", status: en["connections.status.not connected"] }),
  ]);
});

test("an expired connection is told apart from one that is missing", async () => {
  service({ ...everything, [PROJECTS_API]: { status: 409, body: { error: "expired" } } });
  open();
  expect((await part(en["overview.projects"]).findByRole("alert")).textContent).toContain(text("overview.unread.expired", { vendor: "GitHub" }));
});

test("while the cloud is being read the environments say so, and not that it was not read", async () => {
  service(everything);
  const answers = globalThis.fetch as unknown as (url: string) => Promise<unknown>;
  vi.stubGlobal("fetch", (url: string) => (url === CLOUD_API ? new Promise(() => {}) : answers(url)));
  open();
  const loja = await projectBlock("Loja do Bairro");
  expect(loja.getAllByText(en["overview.reading"]).length).toBe(3);
  expect(loja.queryByText(en["overview.status.unread"])).toBeNull();
});

test("without the cloud the projects still show, and nothing is said to be missing from it", async () => {
  service({ ...everything, [CLOUD_API]: { status: 409, body: { error: "not connected" } }, [COSTS_API]: { status: 409, body: { error: "not connected" } } });
  open([connected[0], { ...connected[1], status: "not connected" }, connected[2]]);
  const loja = await projectBlock("Loja do Bairro");
  expect(loja.getAllByText(en["overview.status.unread"]).length).toBe(3);
  expect(loja.getByText(text("overview.environments", { count: 3 }))).toBeTruthy();
  // No cost column, and no line saying an environment is not in the cloud.
  expect(loja.queryByText(en["overview.column.cost"])).toBeNull();
  expect(part(en["overview.attention"]).getAllByRole("listitem").length).toBe(1);
  expect(screen.getAllByText(text("overview.unread.not connected", { vendor: "Google Cloud" })).length).toBe(3);
});

test("when costs cannot be read at all there is no cost item and no cost column", async () => {
  service({ ...everything, [COSTS_API]: { body: { able: false } } });
  open();
  const loja = await projectBlock("Loja do Bairro");
  expect(loja.queryByText(en["overview.column.cost"])).toBeNull();
  expect(within(screen.getByRole("list", { name: en["overview.summary"] })).getAllByRole("link").length).toBe(3);
});

test("a reading that failed asks for attention", async () => {
  service({ ...everything, [CLOUD_API]: { status: 502 } });
  open();
  await projectBlock("Loja do Bairro");
  expect(part(en["overview.attention"]).getByText(text("overview.attention.unread", { what: en["overview.cloud"] }))).toBeTruthy();
});

test("while reading, nothing is said to be fine", () => {
  service(everything);
  open(null);
  expect(screen.queryByText(en["overview.attention.none"])).toBeNull();
  expect(part(en["overview.projects"]).getByText(en["overview.reading"])).toBeTruthy();
});

test("a file that says nothing usable still gives a block, by the name of the repository", () => {
  const blocks = joined({ projects: [{ repository: repository("loja"), file: { found: true, valid: false, problems: [] } }] }, cloud);
  expect(blocks.map((b) => [b.name, b.phase, b.rows.map((r) => r.name)])).toEqual([
    ["ensaio", null, ["dev"]],
    ["loja", null, ["dev", "old", "uat"]],
  ]);
  // The first is in the cloud with no repository; the second took the cloud's environments.
  expect(blocks[0].repository).toBeNull();
  expect(blocks[1].rows.every((r) => !r.inFile && r.inCloud)).toBe(true);
});

test("the status of the system is a count, and one failure asks for attention", async () => {
  const uat = environment("uat", 5);
  uat.components[0].resources[1] = resource("api", "needs attention");
  uat.components[0].resources[2] = resource("worker", "stopped");
  const dev = environment("dev", 3);
  dev.shared = [resource("database", "stopped")];
  dev.components[0].resources = [resource("web", "stopped"), resource("job", "unknown")];
  service({ ...everything, [CLOUD_API]: { body: { ...cloud, projects: [{ name: "loja", environments: [dev, uat] }] } } });
  open();
  const loja = await projectBlock("Loja do Bairro");
  const rows = cards(loja);
  const status = statusOf;
  // dev: nothing fails and nothing runs; one status is not known.
  expect(status(rows[0]).textContent).toBe(text("status.summary.stopped", { stopped: 2, total: 3 }) + text("status.summary.alsoUnknown", { unknown: 1 }));
  expect(status(rows[0]).querySelector(".sign-absent")).toBeTruthy();
  // uat: one failure among five, whatever the others say.
  expect(status(rows[1]).textContent).toBe(text("status.summary.attention", { attention: 1, total: 5 }));
  expect(status(rows[1]).querySelector(".sign-attention")).toBeTruthy();
  const line = part(en["overview.attention"]).getByRole("link", {
    name: text("overview.attention.failing", { count: 1, environment: "uat", project: "Loja do Bairro" }),
  });
  expect(line.getAttribute("href")).toBe(environmentPath("loja", "uat"));
  // A stopped resource alone asks for nothing.
  expect(part(en["overview.attention"]).queryByText(/dev of Loja do Bairro: resources/)).toBeNull();
});

test("a running environment has the sign of fine, and its name leads to its screen", async () => {
  service(everything);
  open();
  const loja = await projectBlock("Loja do Bairro");
  const dev = cards(loja)[0];
  expect(statusOf(dev).querySelector(".sign-fine")).toBeTruthy();
  expect(within(dev).getByRole("link", { name: "dev" }).getAttribute("href")).toBe("/console/projects/loja/dev");
});

test("the status of tenants is apart from the status of the system", async () => {
  const uat = environment("uat", 3);
  uat.tenants = [{ name: "acme", resources: [resource("acme-api", "needs attention"), resource("acme-web")] }];
  service({ ...everything, [CLOUD_API]: { body: { ...cloud, projects: [{ name: "loja", environments: [uat] }] } } });
  open();
  const loja = await projectBlock("Loja do Bairro");
  const cells = all(cards(loja)[1]);
  // The system runs whole; the failure is of a tenant and shows in its column.
  expect(cells[0]).toBe(text("status.summary.fine", { fine: 3, total: 3 }));
  expect(cells[2]).toBe("1" + text("status.summary.attention", { attention: 1, total: 2 }));
  expect(
    part(en["overview.attention"]).getByText(text("overview.attention.failingTenants", { count: 1, environment: "uat", project: "Loja do Bairro" })),
  ).toBeTruthy();
});

test("the version of an environment is one when every component runs the same, otherwise mixed", async () => {
  const dev = environment("dev", 3);
  dev.components = [
    { name: "web", resources: [resource("web", "fine", "1.5.0")] },
    { name: "api", resources: [resource("api", "fine", "1.4.0"), resource("api-migrate", "fine", "1.4.0")] },
  ];
  // What is dedicated to a tenant does not change the version of the system.
  const uat = environment("uat", 3);
  uat.tenants = [{ name: "acme", resources: [resource("acme-api", "fine", "0.9.0")] }];
  // Nothing in old runs a program.
  const old = { ...environment("old", 1), components: [], shared: [] };
  service({ ...everything, [CLOUD_API]: { body: { ...cloud, projects: [{ name: "loja", environments: [dev, uat, old] }] } } });
  open();
  const loja = await projectBlock("Loja do Bairro");
  const version = (row: number) => said(cards(loja)[row - 1], en["overview.column.version"]).textContent;
  expect(version(1)).toBe(text("version.mixed", { count: 2 }));
  expect(version(2)).toBe("1.4.0");
  expect(version(4)).toBe(en["version.none"]);
});

test("the name of a project leads to its screen", async () => {
  service(everything);
  open();
  const loja = await projectBlock("Loja do Bairro");
  expect(loja.getByRole("link", { name: "Loja do Bairro" }).getAttribute("href")).toBe("/console/projects/loja");
});

test("the address of an environment is a link once its door stands in the cloud", async () => {
  const doors = { doors: [{ address: "loja-dev.aleogr.dev", name: "aleogr-dev-loja", project: "loja", environment: "dev", closed: true }] };
  service({ ...everything, [DOORS_API]: { body: doors } });
  open();
  const link = await screen.findByRole("link", { name: "loja-dev.aleogr.dev" });
  expect(link.getAttribute("href")).toBe("https://loja-dev.aleogr.dev");
  // uat has no door yet, and the test project of the same environment name is another project: plain text.
  expect(screen.queryByRole("link", { name: "loja-uat.aleogr.dev" })).toBeNull();
  expect(screen.queryByRole("link", { name: "ensaio-dev.aleogr.dev" })).toBeNull();
  expect(screen.getByText("loja-uat.aleogr.dev")).toBeTruthy();
});
