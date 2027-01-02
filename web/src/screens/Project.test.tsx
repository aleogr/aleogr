import { afterEach, expect, test, vi } from "vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { CONNECTIONS_PATH } from "./Connections";
import { COSTS_API } from "./Costs";
import { CLOUD_API, DOORS_API, PROJECTS_API, joined } from "./Overview";
import { Project, configuration, projectAsked, travelled } from "./Project";
import type { Resource } from "./readings";

afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) =>
  en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));

// The file writes prd before dev: the table follows the way of the
// versions, not the order of the file.
const environment = (name: string, more: Record<string, unknown>) => ({
  name,
  region: "us-central1",
  database: { instance: "shared" },
  access: "closed",
  address: { kind: "aleogr" },
  alias: false,
  tenants: [],
  ...more,
});
const file = {
  version: 1,
  name: "loja",
  displayName: "Loja do Bairro",
  test: false,
  repo: { provider: "github", owner: "example-org", name: "loja", visibility: "private", topics: [], settings: { merge: "squash", wiki: false } },
  cloud: { provider: "gcp" },
  database: { provider: "gcp-cloud-sql" },
  components: [
    { name: "web", kind: "service", stack: "go", version: "1.27", path: "web", address: "main", database: "project", public: true },
    { name: "cleanup", kind: "job", stack: "go", version: "1.27", path: "jobs/cleanup", schedule: "0 3 * * *", database: "none" },
    { name: "help", kind: "static", path: "help", address: "path", public: false },
  ],
  environments: [
    environment("prd", {
      region: "southamerica-east1",
      versions: { source: "promoted", from: "uat", confirm: true },
      database: { instance: "own" },
      access: "open",
      address: { kind: "own", domain: "loja.com.br" },
      alias: true,
      tenants: [{ name: "acme" }],
    }),
    environment("lab", { versions: { source: "promoted", from: "gone" } }),
    environment("uat", { versions: { source: "promoted", from: "dev", confirm: false } }),
    environment("dev", { versions: { source: "latest" } }),
  ],
};
const repository = { name: "loja", owner: "example-org", link: "https://github.example/example-org/loja" };
const answer = (content: unknown, valid = true) => ({
  projects: [
    {
      repository,
      file: { found: true, valid, problems: valid ? [] : [{ where: "components[0].kind", what: "must be service, job or static" }], link: "https://github.example/file", content },
    },
  ],
  notRead: [],
});
const resource = (name: string, kind: string, status: string, fields: Record<string, unknown> = {}): Resource => ({ id: name, kind, name, status, fields });
const image = (component: string, version: string) => ({ version: `registry.example/loja/${component}:${version}` });
// dev runs the newest of everything; uat is one version behind on web, its
// job failed and it has something the file does not; prd is not in the cloud.
const cloud = {
  projects: [
    {
      name: "loja",
      environments: [
        {
          name: "dev",
          box: { id: "aleogr-dev-loja-b7c1" },
          shared: [resource("loja-dev", "database instance", "fine")],
          components: [
            { name: "web", resources: [resource("loja-web", "service", "fine", image("web", "1.5.0"))] },
            {
              name: "cleanup",
              resources: [
                resource("loja-cleanup", "job", "fine", { ...image("cleanup", "1.5.0"), lastRun: "2026-01-14T03:00:00Z" }),
                resource("loja-cleanup-at-3", "scheduled job", "fine", { when: "0 3 * * *", lastResult: "succeeded" }),
              ],
            },
          ],
          tenants: [],
        },
        {
          name: "uat",
          box: { id: "aleogr-uat-loja-c2d3" },
          shared: [],
          components: [
            { name: "web", resources: [resource("loja-web", "service", "needs attention", image("web", "1.4.0"))] },
            { name: "old-api", resources: [resource("loja-old-api", "service", "stopped", image("old-api", "0.9.0"))] },
          ],
          tenants: [{ name: "acme", resources: [resource("acme-web", "service", "fine", image("web", "1.4.0"))] }],
        },
      ],
    },
  ],
};
const costs = {
  able: true,
  projects: [{ name: "loja", environments: [{ name: "dev", box: "aleogr-dev-loja-b7c1", costs: [{ currency: "BRL", gross: 2_000_000, credits: 0, net: 2_000_000 }] }], total: [] }],
  total: [{ currency: "BRL", gross: 9_000_000, credits: 0, net: 9_000_000 }],
};

type Said = { status?: number; body?: unknown };
function service(said: Record<string, Said>) {
  vi.stubGlobal("fetch", (url: string) => {
    const { status = 200, body = {} } = said[url] ?? {};
    return Promise.resolve({ ok: status === 200, status, json: () => Promise.resolve(body) });
  });
}
const openDoor = { doors: [{ address: "loja.com.br", name: "aleogr-prd-loja", project: "loja", environment: "prd", closed: false }] };
const everything = { [DOORS_API]: { body: openDoor }, [PROJECTS_API]: { body: answer(file) }, [CLOUD_API]: { body: cloud }, [COSTS_API]: { body: costs } };

function open(project = "loja") {
  render(
    <I18nProvider>
      <Project project={project} />
    </I18nProvider>,
  );
}
const table = async () => within(await screen.findByRole("table"));
// The cells of the row with this header, one per environment.
const row = (t: ReturnType<typeof within>, name: string | RegExp) =>
  within(t.getByRole("rowheader", { name }).closest("tr")!)
    .getAllByRole("cell")
    .map((c) => c.textContent);

test("the address of a project says its name", () => {
  expect(projectAsked("/console/projects/loja")).toBe("loja");
  expect(projectAsked("/console/projects/loja/uat")).toBeNull();
  expect(projectAsked("/console/projects/")).toBeNull();
  expect(projectAsked("/console/projects/%E0%A4%A")).toBeNull();
});

test("the environments follow the way the versions travel, whatever is outside the chain last", () => {
  const rows = joined(answer(file), cloud).find((b) => b.name === "loja")!.rows;
  expect(rows.map((r) => r.name)).toEqual(["prd", "lab", "uat", "dev"]);
  expect(travelled(rows).map((r) => r.name)).toEqual(["dev", "uat", "prd", "lab"]);
});

test("the header says the names, the phase, the repository and whether the file is valid", async () => {
  service(everything);
  open();
  expect(await screen.findByRole("heading", { name: "Loja do Bairro", level: 1 })).toBeTruthy();
  expect(screen.getByText("loja", { selector: ".project-chips span" })).toBeTruthy();
  expect(screen.getByText(en["overview.phase.launched"])).toBeTruthy();
  expect(screen.queryByText(en["project.test"])).toBeNull();
  const link = screen.getByRole("link", { name: "example-org/loja" });
  expect(link.getAttribute("href")).toBe(repository.link);
  expect(link.parentElement!.textContent).toContain(en["project.visibility.private"]);
  expect(link.parentElement!.textContent).toContain(en["overview.file.valid"]);
});

// The project file says what is wanted; the door says what is.
test("a project is launched only when anyone opens its address, and until then it can be", async () => {
  service({ ...everything, [DOORS_API]: { body: { doors: [{ ...openDoor.doors[0], closed: true }] } } });
  open();
  expect(await screen.findByText(en["overview.phase.incubation"])).toBeTruthy();
  expect(screen.getByRole("link", { name: text("launch.title", { name: "loja" }) }).getAttribute("href")).toBe("/console/launch/loja");
  cleanup();
  service(everything);
  open();
  expect(await screen.findByText(en["overview.phase.launched"])).toBeTruthy();
  expect(screen.queryByRole("link", { name: text("launch.title", { name: "loja" }) })).toBeNull();
  cleanup();
  // The doors were not read: the phase is not known, and is not told.
  service({ ...everything, [DOORS_API]: { status: 424 } });
  open();
  await screen.findByRole("heading", { name: "Loja do Bairro", level: 1 });
  expect(screen.queryByText(en["overview.phase.launched"])).toBeNull();
  expect(screen.queryByText(en["overview.phase.incubation"])).toBeNull();
});

test("a test project is marked", async () => {
  service({ ...everything, [PROJECTS_API]: { body: answer({ ...file, test: true }) } });
  open();
  expect(await screen.findByText(en["project.test"])).toBeTruthy();
});

test("one table has a column for each environment and a row for each property", async () => {
  service(everything);
  open();
  const t = await table();
  const columns = t.getAllByRole("columnheader").map((c) => c.textContent);
  expect(columns).toEqual(["dev", "uat", "prd", "lab"]);
  expect(t.getByRole("link", { name: "uat" }).getAttribute("href")).toBe("/console/projects/loja/uat");
  expect(row(t, en["environment.versions"])).toEqual([
    en["environment.versions.latest"],
    text("environment.versions.promoted", { from: "dev" }),
    text("environment.versions.promoted.confirm", { from: "uat" }),
    text("environment.versions.promoted", { from: "gone" }),
  ]);
  expect(row(t, en["overview.column.status"])).toEqual([
    text("status.summary.fine", { fine: 4, total: 4 }),
    text("status.summary.attention", { attention: 1, total: 2 }),
    en["overview.status.absent"],
    en["overview.status.absent"],
  ]);
  // Tenants: how many, and the status of what is dedicated to them, apart.
  expect(row(t, en["overview.column.tenants"])).toEqual(["0", "0" + text("status.summary.fine", { fine: 1, total: 1 }), "1", "0"]);
  expect(row(t, en["overview.column.address"])).toEqual(["loja-dev.aleogr.dev", "loja-uat.aleogr.dev", "loja.com.br", "loja-lab.aleogr.dev"]);
  expect(row(t, en["overview.column.database"])[2]).toBe(en["overview.database.own"]);
  expect(row(t, en["environment.region"])[2]).toBe("southamerica-east1");
  expect(row(t, en["environment.access"])).toEqual([
    en["environment.access.closed"],
    en["environment.access.closed"],
    en["environment.access.open"],
    en["environment.access.closed"],
  ]);
  expect(row(t, en["environment.alias"])[2]).toBe(text("environment.alias.yes", { address: "loja.aleogr.dev" }));
  expect(row(t, en["overview.column.cost"])).toEqual(["R$2.00", "R$0.00", "R$0.00", "R$0.00"]);
});

test("each component shows its status and its version in each environment", async () => {
  service(everything);
  open();
  const t = await table();
  // The components of the file in its order, then the one only the cloud has.
  const names = t.getAllByRole("rowheader").map((h) => h.firstChild!.textContent);
  expect(names.slice(-4)).toEqual(["web", "cleanup", "help", "old-api"]);
  const web = row(t, /^web/);
  expect(web[0]).toBe(text("status.summary.fine", { fine: 1, total: 1 }) + "1.5.0");
  expect(web[1]).toBe(text("status.summary.attention", { attention: 1, total: 1 }) + "1.4.0");
  // prd is in the file and not in the cloud: its column stays and says so.
  expect(web[2]).toBe(en["overview.status.absent"]);
  const cells = within(t.getByRole("rowheader", { name: /^web/ }).closest("tr")!).getAllByRole("cell");
  expect(cells[0].querySelector(".sign-fine")).toBeTruthy();
  expect(cells[1].querySelector(".sign-attention")).toBeTruthy();
  expect(cells[2].querySelector(".sign-absent")).toBeTruthy();
  // A job adds how its last run went.
  const cleanup = row(t, /^cleanup/);
  expect(cleanup[0]).toContain(text("status.summary.fine", { fine: 2, total: 2 }) + "1.5.0");
  expect(cleanup[0]).toContain(text("environment.detail.lastResult", { value: "succeeded" }));
  expect(cleanup[0]).toMatch(/Last run: Jan 1[34], 2026/);
  // uat is in the cloud and has nothing of cleanup; old-api is only in uat.
  expect(cleanup[1]).toBe(en["overview.status.absent"]);
  expect(row(t, /^old-api/)).toEqual([
    en["overview.status.absent"],
    text("status.summary.stopped", { stopped: 1, total: 1 }) + "0.9.0",
    en["overview.status.absent"],
    en["overview.status.absent"],
  ]);
});

test("a component tells its small properties beside its name", async () => {
  service(everything);
  open();
  const t = await table();
  const said = (name: RegExp) => Array.from(t.getByRole("rowheader", { name }).querySelectorAll("span")).map((x) => x.textContent);
  expect(said(/^web/)).toEqual([
    en["project.component.kind.service"],
    text("project.component.stack", { stack: "go", version: "1.27" }),
    text("project.component.path", { path: "web" }),
    en["project.component.address.main"],
    en["project.component.database"],
    en["project.component.public"],
  ]);
  expect(said(/^cleanup/)).toEqual([
    en["project.component.kind.job"],
    text("project.component.stack", { stack: "go", version: "1.27" }),
    text("project.component.path", { path: "jobs/cleanup" }),
    text("environment.detail.schedule", { value: "0 3 * * *" }),
  ]);
  expect(said(/^help/)).toEqual([en["project.component.kind.static"], text("project.component.path", { path: "help" }), en["project.component.address.path"]]);
  expect(said(/^old-api/)).toEqual([en["project.component.notInFile"]]);
});

test("what needs attention is only of this project, and is absent when nothing does", async () => {
  service(everything);
  open();
  await table();
  const part = within(screen.getByRole("region", { name: en["overview.attention"] }));
  const failing = part.getByRole("link", { name: text("overview.attention.failing", { count: 1, environment: "uat", project: "Loja do Bairro" }) });
  expect(failing.getAttribute("href")).toBe("/console/projects/loja/uat");
  expect(part.getByText(text("overview.attention.notInCloud", { environment: "prd", project: "Loja do Bairro" }))).toBeTruthy();
  // One that only the cloud has left the file halfway: it is finished here.
  expect(part.getByRole("link", { name: en["remove.finish"] })).toBeTruthy();
  // A component the file has and an environment does not run yet.
  const missing = part.getByRole("link", { name: text("overview.attention.missing", { environment: "dev", project: "Loja do Bairro", names: "help" }) });
  expect(missing.getAttribute("href")).toBe("/console/projects/loja/dev");
  expect(part.getByRole("link", { name: text("overview.attention.missing", { environment: "uat", project: "Loja do Bairro", names: "cleanup, help" }) })).toBeTruthy();
  expect(part.getAllByRole("listitem")).toHaveLength(6);
});

test("what could not be read is not said to be missing", async () => {
  const dev = { ...cloud.projects[0].environments[0], notRead: [{ what: "Cloud Run services", kind: "refused", why: "not allowed" }] };
  service({ ...everything, [CLOUD_API]: { body: { projects: [{ name: "loja", environments: [dev] }] } } });
  open();
  await table();
  expect(screen.queryByText(text("overview.attention.missing", { environment: "dev", project: "Loja do Bairro", names: "help" }))).toBeNull();
});

test("a region the environment does not use, and that did not answer, hides nothing missing", async () => {
  const dev = (region: string) => ({ ...cloud.projects[0].environments[0], notRead: [{ what: "Cloud Run jobs", kind: "some regions", why: region }] });
  const only = { ...file, environments: [{ ...file.environments[3], region: "us-central1" }] };
  const missing = text("overview.attention.missing", { environment: "dev", project: "Loja do Bairro", names: "help" });
  const show = async (region: string) => {
    service({ ...everything, [PROJECTS_API]: { body: answer(only) }, [CLOUD_API]: { body: { projects: [{ name: "loja", environments: [dev(region)] }] } } });
    open();
    await table();
  };
  await show("me-central2");
  expect(screen.getByText(missing)).toBeTruthy();
  cleanup();
  await show("me-central2, us-central1");
  expect(screen.queryByText(missing)).toBeNull();
});

test("with nothing to tell, the part of attention is not there", async () => {
  const only = { ...file, components: file.components.filter((c) => c.name !== "help"), environments: [file.environments[3]] };
  const dev = { ...cloud.projects[0].environments[0] };
  service({ ...everything, [PROJECTS_API]: { body: answer(only) }, [CLOUD_API]: { body: { projects: [{ name: "loja", environments: [dev] }] } } });
  open();
  await table();
  expect(screen.queryByRole("region", { name: en["overview.attention"] })).toBeNull();
});

test("a file that is not valid says each problem, and no phase", async () => {
  service({ ...everything, [PROJECTS_API]: { body: answer(file, false) } });
  open();
  await table();
  const part = within(screen.getByRole("region", { name: en["overview.attention"] }));
  expect(part.getByText(text("project.attention.problem", { where: "components[0].kind", what: "must be service, job or static" }))).toBeTruthy();
  expect(screen.getByRole("link", { name: "example-org/loja" }).parentElement!.textContent).toContain(text("overview.file.invalid", { count: 1 }));
  expect(screen.queryByText(en["overview.phase.launched"])).toBeNull();
});

test("the rest of the file is told as name and value pairs, and the whole file can be seen", async () => {
  expect(configuration(file)).toEqual([
    ["version", "1"],
    ["repo.provider", "github"],
    ["repo.owner", "example-org"],
    ["repo.name", "loja"],
    ["repo.visibility", "private"],
    ["repo.topics", "[]"],
    ["repo.settings.merge", "squash"],
    ["repo.settings.wiki", "false"],
    ["cloud.provider", "gcp"],
    ["database.provider", "gcp-cloud-sql"],
  ]);
  expect(configuration({ database: null, repo: { topics: ["a", "b"] } })).toEqual([
    ["database", "null"],
    ["repo.topics", "a, b"],
  ]);
  service(everything);
  open();
  await table();
  const part = within(screen.getByRole("region", { name: en["project.configuration"] }));
  expect(part.getByText("repo.settings.merge").nextElementSibling!.textContent).toBe("squash");
  expect(part.getByRole("link", { name: en["overview.file.see"] }).getAttribute("href")).toBe("https://github.example/file");
  const whole = part.getByText(en["project.file.whole"]).closest("details")!;
  expect(JSON.parse(whole.querySelector("pre")!.textContent!)).toEqual(file);
});

test("a name no file and no cloud has says so", async () => {
  service(everything);
  open("nada");
  expect(await screen.findByText(en["project.none"])).toBeTruthy();
  expect(screen.queryByRole("table")).toBeNull();
});

test("the shared platform is not a project", async () => {
  service({ ...everything, [CLOUD_API]: { body: { projects: [{ name: "shared", environments: [cloud.projects[0].environments[0]] }] } } });
  open("shared");
  expect(await screen.findByText(en["project.none"])).toBeTruthy();
});

test("without the cloud the file is still told, and the screen says what was not read", async () => {
  service({ ...everything, [CLOUD_API]: { status: 409, body: { error: "not connected" } } });
  open();
  const t = await table();
  expect(row(t, en["overview.column.status"])[0]).toBe(en["overview.status.unread"]);
  expect(row(t, /^web/)[0]).toBe(en["overview.status.unread"]);
  expect(row(t, en["environment.region"])[0]).toBe("us-central1");
  const alert = screen.getByRole("alert");
  expect(alert.textContent).toContain(en["environment.unread.cloud"]);
  expect(within(alert).getByRole("link").getAttribute("href")).toBe(CONNECTIONS_PATH);
});

test("without the repository vendor nothing of a project is known", async () => {
  service({ ...everything, [PROJECTS_API]: { status: 409, body: { error: "not connected" } }, [CLOUD_API]: { body: { projects: [] } } });
  open();
  expect((await screen.findByRole("alert")).textContent).toContain(en["environment.unread.file"]);
  expect(screen.queryByText(en["project.none"])).toBeNull();
});

test("a project only the cloud has shows what is there, with no configuration", async () => {
  service({ ...everything, [PROJECTS_API]: { body: { projects: [], notRead: [] } } });
  open();
  const t = await table();
  expect(t.getAllByRole("columnheader").map((c) => c.textContent)).toEqual(["dev", "uat"]);
  expect(row(t, en["environment.versions"])).toEqual([en["overview.unknown"], en["overview.unknown"]]);
  expect(row(t, /^web/)[0]).toBe(text("status.summary.fine", { fine: 1, total: 1 }) + "1.5.0");
  expect(screen.getByText(en["overview.repository.none"])).toBeTruthy();
  expect(screen.queryByRole("region", { name: en["project.configuration"] })).toBeNull();
});

test("without costs the row of cost is not there", async () => {
  service({ ...everything, [COSTS_API]: { body: { able: false } } });
  open();
  const t = await table();
  expect(t.queryByRole("rowheader", { name: en["overview.column.cost"] })).toBeNull();
});
