import { afterEach, expect, test, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { CONNECTIONS_PATH } from "./Connections";
import { DNS_API } from "./Domain";
import { NotManaged, REPOSITORIES_API } from "./NotManaged";
import { CLOUD_API } from "./Overview";

afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) =>
  en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));

const resource = (name: string, kind = "service", status = "fine", more: Record<string, unknown> = {}) => ({ id: `id/${name}`, kind, name, status, ...more });
// Two boxes made by hand, and one environment and the platform of the
// console, each with something made outside inside it.
const cloud = {
  projects: [
    {
      name: "loja",
      environments: [
        { name: "uat", box: { id: "aleogr-uat-loja-c2d3" }, components: [{ name: "api", resources: [resource("loja-api")] }], notManaged: [resource("queue", "weird", "odd", { vendorKind: "Pub/Sub topic" })] },
      ],
    },
    { name: "shared", environments: [{ name: "", box: { id: "aleogr-shared-9f" }, shared: [resource("instance")], notManaged: [resource("bucket", "storage bucket")] }] },
  ],
  mislabelled: [],
  notManaged: [
    {
      box: { id: "old-site-1234", name: "Old site", link: "https://cloud.example/old-site", where: "folders/42" },
      resources: [
        resource("handmade", "service", "needs attention", { region: "southamerica-east1", said: "CONDITION_FAILED", vendorKind: "Cloud Run service" }),
        resource("images", "image registry"),
      ],
      notRead: [
        { what: "Cloud Run jobs", kind: "refused", why: "not allowed" },
        { what: "Cloud SQL instances", kind: "turned off", why: "the vendor answered 403: a long message with a link" },
        { what: "Cloud Scheduler jobs", kind: "some regions", why: "me-central2" },
      ],
    },
    { box: { id: "empty-box" }, resources: [] },
  ],
};
const repositories = {
  repositories: [
    { id: "1", name: "loja", owner: "example-org", link: "https://github.example/example-org/loja", visibility: "private", lastChange: "2026-01-10T10:00:00Z", managed: true },
    { id: "2", name: "notes", owner: "example-org", link: "https://github.example/example-org/notes", visibility: "public", lastChange: "2026-01-14T12:00:00Z", managed: false },
    { id: "3", name: "scripts", owner: "example-org", visibility: "private", managed: false },
  ],
};
const dns = { domain: "loja.com.br", count: { records: 23, managed: 2, notManaged: 21 } };

type Said = { status?: number; body?: unknown };
const everything: Record<string, Said> = { [CLOUD_API]: { body: cloud }, [REPOSITORIES_API]: { body: repositories }, [DNS_API]: { body: dns } };
function service(said: Record<string, Said> = everything) {
  vi.stubGlobal("fetch", (url: string) => {
    const { status = 200, body = {} } = said[url] ?? {};
    return Promise.resolve({ ok: status === 200, status, json: () => Promise.resolve(body) });
  });
}
function open() {
  render(
    <I18nProvider>
      <NotManaged />
    </I18nProvider>,
  );
}
const part = (name: string) => within(screen.getByRole("region", { name }));
const count = (name: string) => screen.getByText(name, { selector: "dt" }).nextElementSibling!.textContent;
const cells = (p: ReturnType<typeof within>, name: string) =>
  within(p.getByRole("rowheader", { name }).closest("tr")!)
    .getAllByRole("cell")
    .map((c) => c.textContent);
const ready = () => screen.findByRole("heading", { name: en["notManaged.boxes"] });

test("the header says the screen never touches, and counts each kind of thing", async () => {
  service();
  open();
  expect(screen.getByRole("heading", { name: en["place.notManaged"], level: 1 })).toBeTruthy();
  expect(screen.getByText(en["notManaged.about"])).toBeTruthy();
  expect(count(en["notManaged.count.boxes"])).toBe(en["overview.reading"]);
  // While it reads, it does not say there is nothing.
  expect(screen.queryByText(en["notManaged.none"])).toBeNull();
  expect(screen.queryByText(en["notManaged.none.read"])).toBeNull();
  await ready();
  expect(count(en["notManaged.count.boxes"])).toBe("2");
  // Two in a box made by hand, and two loose in boxes of the console.
  expect(count(en["notManaged.count.resources"])).toBe("4");
  expect(count(en["notManaged.count.repositories"])).toBe("2");
  expect(count(en["notManaged.count.records"])).toBe("21");
});

test("each box that is not managed is a folded block with its resources", async () => {
  service();
  open();
  await ready();
  const boxes = part(en["notManaged.boxes"]);
  // By name, whatever the order the vendor gave.
  expect(boxes.getAllByRole("heading", { level: 3 }).map((h) => h.textContent)).toEqual(["empty-box", "Old site"]);
  const old = boxes.getByRole("heading", { name: "Old site", level: 3 }).closest("details")!;
  expect(old.open).toBe(false);
  const block = within(old);
  expect(block.getByText("old-site-1234")).toBeTruthy();
  expect(block.getByText(text("notManaged.box.where", { where: "folders/42" }))).toBeTruthy();
  expect(block.getByText(text("notManaged.box.resources", { count: 2 }))).toBeTruthy();
  expect(block.getByRole("link", { name: en["notManaged.box.open"] }).getAttribute("href")).toBe("https://cloud.example/old-site");
  expect(cells(block, "handmade")).toEqual([
    en["resource.kind.service"] + "Cloud Run service",
    "southamerica-east1",
    en["status.needs attention"] + text("environment.said", { said: "CONDITION_FAILED" }),
  ]);
  // Each resource leads to its screen, under Not managed.
  expect(block.getByRole("link", { name: "handmade" }).getAttribute("href")).toBe("/console/not-managed/resource?box=old-site-1234&id=id%2Fhandmade");
  // What could not be read in the box is said beside what was.
  expect(block.getByText(text("environment.attention.notRead", { what: "Cloud Run jobs", why: "not allowed" }))).toBeTruthy();
  // A service not switched on in the box, and a part read in all regions but
  // one, are not said as failures, and the vendor's long message is left out.
  expect(block.getByText(text("environment.attention.turnedOff", { what: "Cloud SQL instances" }))).toBeTruthy();
  expect(block.queryByText(/a long message/)).toBeNull();
  expect(block.getByText(text("environment.attention.someRegions", { what: "Cloud Scheduler jobs", regions: "me-central2" }))).toBeTruthy();
  // A box with no name shows by its identifier, and says it has nothing.
  const empty = within(boxes.getByRole("heading", { name: "empty-box", level: 3 }).closest("details")!);
  expect(empty.getByText(en["notManaged.box.empty"])).toBeTruthy();
  expect(empty.queryByRole("table")).toBeNull();
});

test("no item repeats the mark: the screen already says it", async () => {
  service();
  open();
  await ready();
  expect(screen.queryByText(en["resource.notManaged"])).toBeNull();
});

test("loose resources in boxes of the console say where they are", async () => {
  service();
  open();
  await ready();
  const loose = part(en["notManaged.loose"]);
  expect(loose.getAllByRole("rowheader").map((h) => h.textContent)).toEqual(["queue", "bucket"]);
  expect(cells(loose, "queue")).toEqual([en["resource.kind.other"] + "Pub/Sub topic", "loja · uat", en["status.unknown"]]);
  expect(loose.getByRole("link", { name: "loja · uat" }).getAttribute("href")).toBe("/console/projects/loja/uat");
  expect(loose.getByRole("link", { name: "queue" }).getAttribute("href")).toBe("/console/projects/loja/uat/resource?box=aleogr-uat-loja-c2d3&id=id%2Fqueue");
  // In the box of the platform, which is not a project.
  expect(loose.getByRole("link", { name: en["place.platform"] }).getAttribute("href")).toBe("/console/platform");
  expect(loose.getByRole("link", { name: "bucket" }).getAttribute("href")).toBe("/console/not-managed/resource?box=aleogr-shared-9f&id=id%2Fbucket");
  // What the console manages is not here.
  expect(screen.queryByText("loja-api")).toBeNull();
  expect(screen.queryByText("instance")).toBeNull();
});

test("repositories without a project file show with visibility and last change", async () => {
  service();
  open();
  await ready();
  const repos = part(en["notManaged.repositories"]);
  expect(repos.getAllByRole("rowheader").map((h) => h.textContent)).toEqual(["example-org/notes", "example-org/scripts"]);
  expect(cells(repos, "example-org/notes")).toEqual([en["project.visibility.public"], "Jan 14, 2026"]);
  expect(repos.getByRole("link", { name: "example-org/notes" }).getAttribute("href")).toBe("https://github.example/example-org/notes");
  expect(cells(repos, "example-org/scripts")).toEqual([en["project.visibility.private"], en["overview.unknown"]]);
});

test("DNS records show only as a count that leads to Domain", async () => {
  service();
  open();
  await ready();
  const records = part(en["notManaged.records"]);
  expect(records.getByText(text("notManaged.records.count", { count: 21, domain: "loja.com.br" }), { exact: false })).toBeTruthy();
  expect(records.getByRole("link", { name: en["notManaged.records.see"] }).getAttribute("href")).toBe("/console/domain");
  expect(records.queryByRole("table")).toBeNull();
});

test("a part with nothing is absent, and with nothing at all everything is managed", async () => {
  service({
    [CLOUD_API]: { body: { projects: [{ name: "loja", environments: [{ name: "uat", box: { id: "b" }, notManaged: [] }] }], notManaged: [] } },
    [REPOSITORIES_API]: { body: { repositories: [repositories.repositories[0]] } },
    [DNS_API]: { body: { domain: "loja.com.br", count: { records: 2, managed: 2, notManaged: 0 } } },
  });
  open();
  expect(await screen.findByText(en["notManaged.none"])).toBeTruthy();
  expect(screen.queryAllByRole("region")).toHaveLength(0);
  expect(count(en["notManaged.count.records"])).toBe("0");
});

test("what was not read is said, with the way to Connections, and never counts as nothing", async () => {
  service({
    [CLOUD_API]: { status: 409, body: { error: "expired" } },
    [REPOSITORIES_API]: { status: 409, body: { error: "not connected" } },
    [DNS_API]: { status: 502, body: { error: "unavailable" } },
  });
  open();
  const alerts = await screen.findAllByRole("alert");
  expect(alerts.map((a) => a.textContent)).toEqual([
    text("notManaged.unread", { what: en["notManaged.what.cloud"] }) + " " + text("overview.unread.expired", { vendor: en["connections.vendor.gcp"] }) + " " + en["frame.warning.link"],
    text("notManaged.unread", { what: en["notManaged.what.repositories"] }) +
      " " +
      text("overview.unread.not connected", { vendor: en["connections.vendor.github"] }) +
      " " +
      en["frame.warning.link"],
    text("notManaged.unread", { what: en["notManaged.what.records"] }) + " " + en["overview.unread.failed"],
  ]);
  expect(within(alerts[0]).getByRole("link").getAttribute("href")).toBe(CONNECTIONS_PATH);
  expect(count(en["notManaged.count.boxes"])).toBe(en["notManaged.notRead"]);
  expect(count(en["notManaged.count.repositories"])).toBe(en["notManaged.notRead"]);
  // Nothing was read: the screen does not say everything is managed.
  expect(screen.queryByText(en["notManaged.none"])).toBeNull();
  expect(screen.getByText(en["notManaged.none.read"])).toBeTruthy();
});
