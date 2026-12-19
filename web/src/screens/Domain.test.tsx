import { afterEach, expect, test, vi } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { CONNECTIONS_PATH } from "./Connections";
import { DNS_API, Domain, DomainRecord, recordAsked, recordPath } from "./Domain";
import { CLOUD_API, PROJECTS_API } from "./Overview";

afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) =>
  en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));

const LINK = "https://dns.example/loja.com.br/records";
const rec = (id: string, name: string, type: string, content: string, purpose: string, more: Record<string, unknown> = {}) => ({
  id,
  name,
  type,
  content,
  purpose,
  why: `Why ${id}.`,
  link: LINK,
  ttl: 0,
  labels: {},
  managed: false,
  properties: { id, name, type, content, comment: "" },
  ...more,
});
const mark = (project: string, environment: string) => ({ managed: true, labels: { "aleogr-project": project, "aleogr-environment": environment } });
const groups = [
  {
    purpose: "domain proof",
    records: [rec("p2", "loja.com.br", "TXT", "shop-verification=abc", "domain proof"), rec("p1", "_acme-challenge.loja.com.br", "TXT", "xyz", "domain proof")],
  },
  { purpose: "e-mail", records: [rec("m1", "loja.com.br", "MX", "mail.example.net", "e-mail", { ttl: 3600 })] },
  {
    purpose: "project address",
    records: [
      rec("a3", "www.loja.com.br", "CNAME", "elsewhere.example.net", "project address", { proxied: false }),
      rec("a1", "loja.com.br", "A", "192.0.2.10", "project address", { proxied: true, ...mark("loja", "prd") }),
      rec("a2", "old.loja.com.br", "CNAME", "gone.example.net", "project address", { ...mark("loja", "dev"), ttl: 300 }),
      rec("a4", "db.loja.com.br", "A", "192.0.2.20", "project address", { ...mark("shared", "") }),
    ],
  },
  { purpose: "other", records: [rec("o1", "_sip._tcp.loja.com.br", "SRV", "0 5 5060 sip.example.net", "other")] },
];
const dns = { domain: "loja.com.br", vendor: "cloudflare", groups, count: { records: 8, managed: 3, notManaged: 5 } };
const environment = (name: string, domain: string) => ({ name, region: "us-central1", access: "open", address: { kind: "own", domain }, database: null, tenants: [] });
const projects = {
  projects: [
    {
      repository: { name: "loja", owner: "example-org", link: "https://github.example/example-org/loja" },
      file: { found: true, valid: true, content: { name: "loja", environments: [environment("dev", "dev.loja.com.br"), environment("uat", "uat.loja.com.br"), environment("prd", "loja.com.br")] } },
    },
  ],
};
// uat and prd are in the cloud; dev is not.
const cloud = { projects: [{ name: "loja", environments: [{ name: "uat", box: { id: "b-uat" } }, { name: "prd", box: { id: "b-prd" } }] }], notManaged: [] };

type Said = { status?: number; body?: unknown };
const everything: Record<string, Said> = { [DNS_API]: { body: dns }, [PROJECTS_API]: { body: projects }, [CLOUD_API]: { body: cloud } };
function service(said: Record<string, Said> = everything) {
  vi.stubGlobal("fetch", (url: string) => {
    const { status = 200, body = {} } = said[url] ?? {};
    return Promise.resolve({ ok: status === 200, status, json: () => Promise.resolve(body) });
  });
}
const open = (what = <Domain />) => render(<I18nProvider>{what}</I18nProvider>);
const part = (name: string) => within(screen.getByRole("region", { name }));
// The name of each row: the link, without the tip that goes with it.
const headers = (p: ReturnType<typeof within>) => p.getAllByRole("rowheader").map((h: HTMLElement) => (h.querySelector("a") ?? h).textContent);
const row = (p: ReturnType<typeof within>, n: number) =>
  within(p.getAllByRole("row")[n])
    .getAllByRole("cell")
    .map((c) => c.textContent);
// The explained fields are a list: the names, and what one field says.
const names = (p: ReturnType<typeof within>) => p.getAllByRole("term").map((h: HTMLElement) => h.textContent);
const field = (p: ReturnType<typeof within>, n: number) => [...p.getAllByRole("term")[n - 1].parentElement!.querySelectorAll("dd")].map((d) => d.textContent);
const said = (name: string) => screen.getByText(name, { selector: "dt" }).nextElementSibling!;
const ready = () => screen.findByRole("heading", { name: "loja.com.br", level: 1 });

test("the header says the domain, the provider and how many records are and are not managed", async () => {
  service();
  open();
  expect(screen.getByRole("heading", { name: en["place.domain"], level: 1 })).toBeTruthy();
  await ready();
  expect(said(en["domain.provider"]).textContent).toBe(en["connections.vendor.cloudflare"]);
  expect(said(en["domain.count.records"]).textContent).toBe("8");
  expect(said(en["domain.count.managed"]).textContent).toBe("3");
  expect(said(en["domain.count.notManaged"]).textContent).toBe("5");
  expect(screen.getByRole("link", { name: en["domain.open"] }).getAttribute("href")).toBe(LINK);
});

test("the groups come in the order of the layout, with what the console could not classify last", async () => {
  service();
  open();
  await ready();
  expect(screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent)).toEqual([
    en["overview.attention"],
    en["domain.group.domain proof"],
    en["domain.group.e-mail"],
    en["domain.group.project address"],
    en["domain.group.other"],
  ]);
});

test("domain proofs, e-mail and other show name, type, content and managed, and what it is for in a tip on the name", async () => {
  service();
  open();
  await ready();
  const proofs = part(en["domain.group.domain proof"]);
  expect(proofs.getAllByRole("columnheader").map((h) => h.textContent)).toEqual([
    en["resource.column.name"],
    en["domain.column.type"],
    en["domain.column.content"],
    en["domain.column.managed"],
  ]);
  // By name, whatever the order the provider gave.
  expect(headers(proofs)).toEqual(["_acme-challenge.loja.com.br", "loja.com.br"]);
  expect(row(proofs, 1)).toEqual(["TXT", "xyz", en["domain.no"]]);
  expect(row(part(en["domain.group.e-mail"]), 1)).toEqual(["MX", "mail.example.net", en["domain.no"]]);
  // What a record is for is a tip that describes its name, in every table.
  const tips = screen.getAllByRole("tooltip", { hidden: true });
  expect(tips.length).toBe(document.querySelectorAll(".domain-records tbody tr").length);
  for (const tip of tips) {
    const link = tip.previousElementSibling!;
    expect(link.getAttribute("aria-describedby")).toBe(tip.id);
    expect(tip.textContent).toBe(`Why ${tip.id.replace("domain-tip-", "")}.`);
    expect(tip.className).toBe("domain-tip");
    expect(tip.parentElement!.className).toBe("domain-named");
  }
  expect(headers(part(en["domain.group.other"]))).toEqual(["_sip._tcp.loja.com.br"]);
});

test("project addresses show where they point, the proxy, the project and the environment", async () => {
  service();
  open();
  await ready();
  const addresses = part(en["domain.group.project address"]);
  expect(addresses.getAllByRole("columnheader").map((h) => h.textContent)).toEqual([
    en["resource.column.name"],
    en["domain.column.type"],
    en["domain.column.pointsTo"],
    en["domain.column.proxy"],
    en["domain.column.project"],
    en["domain.column.environment"],
    en["domain.column.managed"],
  ]);
  expect(headers(addresses)).toEqual(["db.loja.com.br", "loja.com.br", "old.loja.com.br", "www.loja.com.br"]);
  expect(row(addresses, 2)).toEqual(["A", "192.0.2.10", en["domain.proxy.on"], "loja", "prd", en["domain.yes"]]);
  expect(addresses.getAllByRole("link", { name: "loja" })[0].getAttribute("href")).toBe("/console/projects/loja");
  expect(addresses.getByRole("link", { name: "prd" }).getAttribute("href")).toBe("/console/projects/loja/prd");
  // The provider said nothing about a proxy for this one.
  expect(row(addresses, 3)[2]).toBe(en["domain.proxy.none"]);
  // A record that is not managed has neither project nor environment.
  expect(row(addresses, 4)).toEqual(["CNAME", "elsewhere.example.net", en["domain.proxy.off"], "", "", en["domain.no"]]);
  // The shared platform is no project: its name is no link.
  expect(row(addresses, 1).slice(3)).toEqual(["shared", "", en["domain.yes"]]);
  expect(addresses.queryByRole("link", { name: "shared" })).toBeNull();
});

test("the filter by project is always there and narrows the addresses", async () => {
  service();
  open();
  await ready();
  const addresses = part(en["domain.group.project address"]);
  const filter = addresses.getByRole("combobox", { name: en["domain.filter"] });
  expect(within(filter).getAllByRole("option").map((o) => o.textContent)).toEqual([en["domain.filter.all"], "loja", "shared", en["domain.filter.none"]]);
  fireEvent.change(filter, { target: { value: "loja" } });
  expect(headers(addresses)).toEqual(["loja.com.br", "old.loja.com.br"]);
  expect(addresses.getByText(text("resource.filter.count", { count: 2, total: 4 }))).toBeTruthy();
  fireEvent.change(filter, { target: { value: " " } });
  expect(headers(addresses)).toEqual(["www.loja.com.br"]);
});

test("each record leads to its own screen, under Domain", async () => {
  service();
  open();
  await ready();
  const link = part(en["domain.group.e-mail"]).getByRole("link", { name: "loja.com.br" });
  expect(link.getAttribute("href")).toBe("/console/domain/record?id=m1&name=loja.com.br");
  expect(recordPath("a b", "x.loja.com.br")).toBe("/console/domain/record?id=a%20b&name=x.loja.com.br");
  expect(recordAsked("/console/domain/record", "?id=a%20b&name=x.loja.com.br")).toEqual({ id: "a b", name: "x.loja.com.br" });
  expect(recordAsked("/console/domain/record", "")).toBeNull();
  expect(recordAsked("/console/domain", "?id=m1")).toBeNull();
});

test("needs attention: an environment in the cloud without its record, and a record for an environment that is not there", async () => {
  service();
  open();
  await ready();
  const attention = part(en["overview.attention"]);
  await attention.findAllByRole("listitem");
  expect(attention.getAllByRole("listitem").map((i) => i.textContent)).toEqual([
    text("domain.attention.noRecord", { project: "loja", environment: "uat", address: "uat.loja.com.br" }),
    text("domain.attention.notInCloud", { name: "old.loja.com.br", project: "loja", environment: "dev" }),
  ]);
  const links = attention.getAllByRole("link").map((l) => l.getAttribute("href"));
  expect(links).toEqual(["/console/projects/loja/uat", "/console/domain/record?id=a2&name=old.loja.com.br"]);
  expect(screen.queryByText(en["domain.attention.unchecked"])).toBeNull();
});

test("with nothing to say, needs attention and other are absent, and an empty group says so", async () => {
  service({
    ...everything,
    [DNS_API]: { body: { domain: "loja.com.br", vendor: "cloudflare", groups: [groups[2]].map((g) => ({ ...g, records: [g.records[1]] })), count: { records: 1, managed: 1, notManaged: 0 } } },
    [CLOUD_API]: { body: { projects: [{ name: "loja", environments: [{ name: "prd", box: { id: "b-prd" } }] }] } },
  });
  open();
  await ready();
  expect(screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent)).toEqual([
    en["domain.group.domain proof"],
    en["domain.group.e-mail"],
    en["domain.group.project address"],
  ]);
  expect(part(en["domain.group.e-mail"]).getByText(en["domain.group.none"])).toBeTruthy();
});

test("when the projects or the cloud were not read, the screen says the comparison was not made", async () => {
  service({ ...everything, [CLOUD_API]: { status: 409, body: { error: "expired" } } });
  open();
  await ready();
  expect(await screen.findByText(en["domain.attention.unchecked"])).toBeTruthy();
  expect(screen.queryByRole("heading", { name: en["overview.attention"] })).toBeNull();
  // The records show all the same.
  expect(headers(part(en["domain.group.e-mail"]))).toEqual(["loja.com.br"]);
});

test("when the records were not read, the screen says why and leads to Connections", async () => {
  service({ [DNS_API]: { status: 409, body: { error: "not connected" } } });
  open();
  const alert = await screen.findByRole("alert");
  expect(alert.textContent).toBe(
    en["domain.unread"] + " " + text("overview.unread.not connected", { vendor: en["connections.vendor.cloudflare"] }) + " " + en["frame.warning.link"],
  );
  expect(within(alert).getByRole("link").getAttribute("href")).toBe(CONNECTIONS_PATH);
  expect(screen.queryByRole("table")).toBeNull();
});

test("the screen of a record that is not managed: what it is for, its fields and everything the provider returned", async () => {
  service();
  open(<DomainRecord id="m1" name="loja.com.br" />);
  expect(screen.getByRole("heading", { name: "loja.com.br", level: 1 })).toBeTruthy();
  await screen.findByText(text("domain.record.kind", { type: "MX" }));
  expect(screen.getByText(en["resource.notManaged"])).toBeTruthy();
  expect(said(en["domain.column.what"]).textContent).toBe(en["domain.purpose.e-mail"] + "Why m1.");
  expect(said(en["resource.serves"]).textContent).toBe(en["domain.record.serves.none"]);
  expect(said(en["place.domain"]).textContent).toBe("loja.com.br");
  const fields = part(en["resource.fields"]);
  expect(names(fields)).toEqual([en["domain.column.type"], en["domain.column.content"], en["domain.field.ttl"]]);
  // A list, and no table: a long value takes the whole width.
  expect(fields.queryByRole("table")).toBeNull();
  expect(fields.getAllByRole("term")[0].closest("dl")?.className).toBe("resource-fields");
  expect(field(fields, 1)).toEqual(["MX", en["domain.field.type.about"]]);
  expect(field(fields, 3)).toEqual([text("domain.field.ttl.seconds", { seconds: 3600 }), en["domain.field.ttl.about"]]);
  expect(screen.getByText(en["resource.labels.none"])).toBeTruthy();
  expect(screen.getByText(text("resource.all.count", { count: 5 }))).toBeTruthy();
});

test("the screen of a record the console manages: the mark, whom it serves, the proxy and the labels", async () => {
  service();
  open(<DomainRecord id="a1" name="loja.com.br" />);
  await screen.findByText(text("domain.record.kind", { type: "A" }));
  expect(screen.getByText(en["resource.managed"])).toBeTruthy();
  expect(said(en["resource.serves"]).textContent).toBe(text("resource.serves.environment", { name: "prd" }) + text("resource.serves.project", { name: "loja" }));
  const fields = part(en["resource.fields"]);
  expect(names(fields)).toEqual([en["domain.column.type"], en["domain.column.pointsTo"], en["domain.column.proxy"], en["domain.field.ttl"]]);
  expect(field(fields, 3)[0]).toBe(en["domain.proxy.on"]);
  expect(field(fields, 4)[0]).toBe(en["domain.field.ttl.auto"]);
  expect(headers(part(en["resource.labels"]))).toEqual(["aleogr-environment", "aleogr-project"]);
});

test("a record that is not in the domain any more says so", async () => {
  service();
  open(<DomainRecord id="gone" name="was.loja.com.br" />);
  expect(await screen.findByText(en["domain.record.none"])).toBeTruthy();
  expect(screen.getByRole("heading", { name: "was.loja.com.br", level: 1 })).toBeTruthy();
});

test("a purpose the screen does not know goes with Other; a record of the platform and a text record raise nothing", async () => {
  const odd = [
    { purpose: "new kind", records: [rec("x1", "odd.loja.com.br", "LOC", "somewhere", "new kind")] },
    {
      purpose: "project address",
      records: [rec("a1", "loja.com.br", "A", "192.0.2.10", "project address", mark("loja", "prd")), rec("a5", "db.loja.com.br", "A", "192.0.2.20", "project address", mark("shared", "main"))],
    },
    // A text record with the name of the address of uat is not its address.
    { purpose: "domain proof", records: [rec("p9", "uat.loja.com.br", "TXT", "shop-verification=abc", "domain proof")] },
  ];
  service({ ...everything, [DNS_API]: { body: { domain: "loja.com.br", vendor: "cloudflare", groups: odd } } });
  open();
  await ready();
  expect(headers(part(en["domain.group.other"]))).toEqual(["odd.loja.com.br"]);
  const attention = part(en["overview.attention"]);
  expect(attention.getAllByRole("listitem").map((i) => i.textContent)).toEqual([
    text("domain.attention.noRecord", { project: "loja", environment: "uat", address: "uat.loja.com.br" }),
  ]);
  // Without the count of the service, the screen counts by itself.
  expect(said(en["domain.count.records"]).textContent).toBe("4");
  expect(said(en["domain.count.managed"]).textContent).toBe("2");
});

test("while the projects and the cloud are being read, the screen does not say the comparison failed", async () => {
  vi.stubGlobal("fetch", (url: string) =>
    url === DNS_API ? Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve(dns) }) : new Promise(() => {}),
  );
  open();
  await ready();
  expect(screen.queryByText(en["domain.attention.unchecked"])).toBeNull();
});

test("each column says what a narrow window does with it: only name, type, content and managed stay", async () => {
  service();
  open();
  await ready();
  // The kind of each column, in order, read from its title and from a row.
  const kinds = (name: string) => {
    const p = part(name);
    const of = (cells: HTMLElement[]) => cells.map((c) => c.className.replace("domain-", ""));
    const title = of(p.getAllByRole("columnheader"));
    const first = p.getAllByRole("row")[1];
    expect(of([within(first).getByRole("rowheader"), ...within(first).getAllByRole("cell")])).toEqual(title);
    return title;
  };
  expect(kinds(en["domain.group.domain proof"])).toEqual(["name", "type", "content", "managed"]);
  expect(kinds(en["domain.group.e-mail"])).toEqual(["name", "type", "content", "managed"]);
  // Proxy, project and environment are left for the screen of the record.
  expect(kinds(en["domain.group.project address"])).toEqual(["name", "type", "content", "wide", "wide", "wide", "managed"]);
  // The table is one that folds, and never one that scrolls sideways.
  expect(document.querySelectorAll(".domain-records").length).toBe(4);
  // A row that folds is not laid out as a table any more: every part says
  // what it is in words of its own.
  for (const tag of ["table", "thead", "tbody", "tr", "th", "td"]) {
    for (const e of document.querySelectorAll(`.domain-records ${tag}`)) expect(e.getAttribute("role"), tag).toBeTruthy();
  }
});

test("when the doors of the console were not read, the addresses say a record may show as not managed", async () => {
  service();
  const first = open();
  await ready();
  expect(screen.queryByText(en["domain.doors.unread"])).toBeNull();
  first.unmount();
  service({ ...everything, [DNS_API]: { body: { ...dns, doors: "not read" } } });
  open();
  expect(await screen.findByText(en["domain.doors.unread"])).toBeTruthy();
});
