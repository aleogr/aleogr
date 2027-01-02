import { afterEach, expect, test, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { ThemeProvider } from "../theme/ThemeProvider";
import { CONNECTIONS_API, Connections, backFrom, useConnections, type Connection, type Session } from "./Connections";

afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) =>
  en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));

const github: Connection = {
  family: "repository",
  vendor: "github",
  status: "connected",
  account: "operator",
  since: "2026-01-01T09:00:00Z",
  until: "with the session",
  reach: { accounts: ["operator", "acme"], can: ["contents: read", "metadata: read"], sees: "Two repositories.", manage: "https://github.example/settings" },
};
const gcp: Connection = { family: "cloud", vendor: "gcp", status: "not connected" };
const cloudflare: Connection = {
  family: "dns",
  vendor: "cloudflare",
  status: "connected",
  account: "loja.com.br",
  since: "2025-12-01T10:00:00Z",
  until: "no end",
  reach: { accounts: ["loja.com.br"], can: ["DNS: read the records of the domains it reaches, and which they are"], manage: "https://dash.example/tokens" },
};

// The service of the test: it answers the list (which a test may change
// between readings) and remembers every call.
function service(list: Connection[] | (() => Connection[]), disconnects = true) {
  const calls: { url: string; method: string }[] = [];
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    const method = init?.method ?? "GET";
    calls.push({ url, method });
    if (method === "POST") return Promise.resolve({ ok: disconnects });
    const connections = typeof list === "function" ? list() : list;
    return Promise.resolve({ ok: true, json: () => Promise.resolve({ connections }) });
  });
  return calls;
}

// The screen with a reading of its own, as the console gives it one.
function Alone({ search, session }: { search: string; session: Session }) {
  return <Connections reading={useConnections()} search={search} session={session} />;
}

function open(search = "", session: Session = {}) {
  return render(
    <I18nProvider>
      <ThemeProvider>
        <Alone search={search} session={session} />
      </ThemeProvider>
    </I18nProvider>,
  );
}

const block = (name: string) => screen.findByRole("region", { name });

test("each connection shows its status, what it is for, its properties and what it can do", async () => {
  service([github, gcp, cloudflare]);
  open();
  expect(await screen.findByText(text("connections.count", { connected: 2, total: 3 }))).toBeTruthy();

  const hub = within(await block(en["connections.vendor.github"]));
  expect(hub.getByText(en["connections.status.connected"])).toBeTruthy();
  expect(hub.getByText(en["connections.for.github"])).toBeTruthy();
  expect(hub.getByText("operator")).toBeTruthy();
  expect(hub.getByText("operator, acme")).toBeTruthy();
  expect(hub.getByText(en["connections.kept.borrowed"])).toBeTruthy();
  expect(hub.getByText(en["connections.until.session"])).toBeTruthy();
  expect(hub.getByText("contents: read")).toBeTruthy();
  expect(hub.getByText("Two repositories.")).toBeTruthy();
  expect(hub.getByRole("button", { name: en["connections.disconnect"] })).toBeTruthy();

  const cloud = within(await block(en["connections.vendor.gcp"]));
  expect(cloud.getByText(en["connections.status.not connected"])).toBeTruthy();
  const connect = cloud.getByRole("link", { name: en["connections.connect"] });
  expect(connect.getAttribute("href")).toBe(`${CONNECTIONS_API}/gcp/connect`);
});

test("the connection kept in the secret store shows its state and where it is changed, and has no button", async () => {
  service([github, gcp, cloudflare]);
  open();
  const dns = within(await block(en["connections.vendor.cloudflare"]));
  expect(dns.getByText(en["connections.status.connected"])).toBeTruthy();
  expect(dns.getByText(en["connections.kept.vault"])).toBeTruthy();
  expect(dns.getByText(en["connections.until.never"])).toBeTruthy();
  expect(dns.getByText(en["connections.vault.change"])).toBeTruthy();
  const manage = dns.getByRole("link", { name: text("connections.manage", { vendor: "Cloudflare" }) });
  expect(manage.getAttribute("href")).toBe("https://dash.example/tokens");
  expect(dns.queryByRole("button")).toBeNull();
  expect(dns.queryByRole("link", { name: en["connections.connect"] })).toBeNull();
  expect(dns.queryByRole("link", { name: en["connections.reconnect"] })).toBeNull();
});

test("an expired token in the secret store still has no button", async () => {
  service([github, gcp, { ...cloudflare, status: "expired", reach: undefined }]);
  open();
  const dns = within(await block(en["connections.vendor.cloudflare"]));
  expect(dns.getByText(en["connections.status.expired"])).toBeTruthy();
  expect(dns.queryByRole("button")).toBeNull();
  expect(dns.queryByRole("link", { name: en["connections.reconnect"] })).toBeNull();
});

test("disconnect asks first, and only a yes ends the connection", async () => {
  let list = [github, gcp, cloudflare];
  const calls = service(() => list);
  open();
  const hub = within(await block(en["connections.vendor.github"]));
  fireEvent.click(hub.getByRole("button", { name: en["connections.disconnect"] }));
  expect(hub.getByText(text("connections.disconnect.ask", { vendor: "GitHub" }))).toBeTruthy();

  // Keeping it calls nothing.
  fireEvent.click(hub.getByRole("button", { name: en["connections.disconnect.no"] }));
  expect(calls.filter((c) => c.method === "POST")).toEqual([]);
  expect(hub.queryByRole("alertdialog")).toBeNull();

  fireEvent.click(hub.getByRole("button", { name: en["connections.disconnect"] }));
  list = [{ family: "repository", vendor: "github", status: "not connected" }, gcp, cloudflare];
  fireEvent.click(hub.getByRole("button", { name: text("connections.disconnect.yes", { vendor: "GitHub" }) }));
  await waitFor(() =>
    expect(calls.filter((c) => c.method === "POST")).toEqual([{ url: `${CONNECTIONS_API}/github/disconnect`, method: "POST" }]),
  );
  // The screen reads again and shows the new state.
  expect(await screen.findByText(text("connections.count", { connected: 1, total: 3 }))).toBeTruthy();
});

test("a disconnect that fails says so", async () => {
  service([github, gcp, cloudflare], false);
  open();
  const hub = within(await block(en["connections.vendor.github"]));
  fireEvent.click(hub.getByRole("button", { name: en["connections.disconnect"] }));
  fireEvent.click(hub.getByRole("button", { name: text("connections.disconnect.yes", { vendor: "GitHub" }) }));
  expect(await screen.findByText(en["connections.disconnect.failed"])).toBeTruthy();
});

test("what is down comes first, with its error and the prominent button", async () => {
  const expired: Connection = { ...gcp, status: "expired", lastError: { what: "the access ended", when: "2026-01-01T10:00:00Z" } };
  service([github, expired, cloudflare]);
  open();
  await block(en["connections.vendor.gcp"]);
  const names = screen.getAllByRole("region").map((r) => r.querySelector("h2")?.textContent);
  expect(names.slice(0, 3)).toEqual(["Google Cloud", "GitHub", "Cloudflare"]);
  const cloud = within(await block(en["connections.vendor.gcp"]));
  expect(cloud.getByText(en["connections.error"])).toBeTruthy();
  expect(cloud.getByText(/the access ended/)).toBeTruthy();
  const again = cloud.getByRole("link", { name: en["connections.reconnect"] });
  expect(again.className).toContain("connections-prominent");
});

test("the first time, the screen says where to start and GitHub is the prominent button", async () => {
  const none = (vendor: string, family: string): Connection => ({ vendor, family, status: "not connected" });
  // The token in the secret store is already there: it does not count.
  service([none("github", "repository"), none("gcp", "cloud"), cloudflare]);
  open();
  expect(await screen.findByText(en["connections.start"])).toBeTruthy();
  const hub = within(await block(en["connections.vendor.github"]));
  expect(hub.getByRole("link", { name: en["connections.connect"] }).className).toContain("connections-prominent");
  const cloud = within(await block(en["connections.vendor.gcp"]));
  expect(cloud.getByRole("link", { name: en["connections.connect"] }).className).not.toContain("connections-prominent");
});

test("with one borrowed connection made, the screen does not say where to start", async () => {
  service([github, gcp, cloudflare]);
  open();
  await block(en["connections.vendor.github"]);
  expect(screen.queryByText(en["connections.start"])).toBeNull();
});

test("a vendor the service was not set up for says so and has no button", async () => {
  service([github, gcp, { family: "dns", vendor: "cloudflare", status: "not configured" }]);
  open();
  expect(await screen.findByText(en["connections.notSetUp"])).toBeTruthy();
});

test("the sentence of coming back is said once: the address is cleaned and an action takes it away", async () => {
  let list = [github, gcp, cloudflare];
  service(() => list);
  window.history.replaceState(null, "", "/console/connections?github=connected");
  open("?github=connected");
  const said = text("connections.back.connected", { vendor: "GitHub" });
  expect(await screen.findByText(said)).toBeTruthy();
  expect(window.location.search).toBe("");

  const hub = within(await block(en["connections.vendor.github"]));
  fireEvent.click(hub.getByRole("button", { name: en["connections.disconnect"] }));
  list = [{ family: "repository", vendor: "github", status: "not connected" }, gcp, cloudflare];
  fireEvent.click(hub.getByRole("button", { name: text("connections.disconnect.yes", { vendor: "GitHub" }) }));
  expect(await screen.findByText(text("connections.count", { connected: 1, total: 3 }))).toBeTruthy();
  expect(screen.queryByText(said)).toBeNull();
});

test("coming back from the vendor, the screen says how it went", async () => {
  service([github, gcp, cloudflare]);
  open("?gcp=cancelled");
  expect(await screen.findByText(text("connections.back.cancelled", { vendor: "Google Cloud" }))).toBeTruthy();
  expect(backFrom("?github=connected")).toEqual({ vendor: "github", how: "connected" });
  expect(backFrom("?github=anything")).toBeNull();
  expect(backFrom("?other=connected")).toBeNull();
});

test("who is signed in shows apart, without a name or an address", async () => {
  service([github, gcp, cloudflare]);
  open("", { doorkeeper: "google", since: "2026-01-01T09:00:00Z" });
  const who = within(await block(en["connections.signedIn"]));
  expect(who.getByText(en["connections.signedIn.who"])).toBeTruthy();
  expect(who.getByText(en["connections.signedIn.google"])).toBeTruthy();
  expect(who.getByText(en["connections.signedIn.note"])).toBeTruthy();
  expect(document.body.textContent).not.toContain("@");
});

test("a stored token never shows, whatever the service sends", async () => {
  const leaking = { ...cloudflare, token: "secret-token-value", reach: { ...cloudflare.reach, token: "secret-token-value" } };
  service([github, gcp, leaking as Connection]);
  open();
  await block(en["connections.vendor.cloudflare"]);
  expect(document.body.innerHTML).not.toContain("secret-token-value");
});

test("when the connections cannot be read, the screen says so and reads again on request", async () => {
  let ok = false;
  vi.stubGlobal("fetch", () =>
    Promise.resolve({ ok, json: () => Promise.resolve({ connections: [github, gcp, cloudflare] }) }),
  );
  open();
  expect(await screen.findByText(en["connections.unread"])).toBeTruthy();
  ok = true;
  fireEvent.click(screen.getByRole("button", { name: en["connections.again"] }));
  expect(await screen.findByText(text("connections.count", { connected: 2, total: 3 }))).toBeTruthy();
});

// Delivery 2: the level of the access, and how it goes up and down.
const reading: Connection = { ...github, access: "read", raise: "vendor" };
const writing: Connection = {
  ...github,
  access: "write",
  raise: "vendor",
  write: { since: "2026-01-01T10:00:00Z", until: "with the session", reach: { can: ["contents: write"], sees: "One repository.", manage: "https://github.example/apps/writer" } },
};

test("at reading, the access line says so and offers to raise at the vendor", async () => {
  service([reading, gcp, cloudflare]);
  open();
  const block = within(await screen.findByRole("region", { name: text("connections.vendor.github") }));
  expect(block.getByLabelText(text("connections.access.read.is"))).toBeTruthy();
  expect(block.getByText(text("connections.access.read.says"))).toBeTruthy();
  expect(block.getByRole("link", { name: text("connections.raise") }).getAttribute("href")).toBe(`${CONNECTIONS_API}/github/raise`);
  expect(block.queryByRole("button", { name: text("connections.lower") })).toBeNull();
  expect(block.getByText(text("connections.can.write.none"))).toBeTruthy();
  expect(screen.getByText(text("connections.count.write", { writing: 0 }))).toBeTruthy();
});

test("at writing, the line shows since when, what can be written, and lowers at once", async () => {
  let list = [writing, gcp, cloudflare];
  const calls = service(() => list);
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    calls.push({ url, method: init?.method ?? "GET" });
    if (init?.method === "POST") {
      list = [reading, gcp, cloudflare];
      return Promise.resolve({ ok: true, json: () => Promise.resolve({ reconnect: "" }) });
    }
    return Promise.resolve({ ok: true, json: () => Promise.resolve({ connections: list }) });
  });
  open();
  const block = within(await screen.findByRole("region", { name: text("connections.vendor.github") }));
  expect(block.getByLabelText(text("connections.access.write.is"))).toBeTruthy();
  expect(block.getByText("contents: write")).toBeTruthy();
  expect(block.getByText("One repository.")).toBeTruthy();
  expect(screen.getByText(text("connections.count.write", { writing: 1 }))).toBeTruthy();
  expect(block.queryByRole("link", { name: text("connections.raise") })).toBeNull();
  fireEvent.click(block.getByRole("button", { name: text("connections.lower") }));
  await waitFor(() => expect(calls.some((c) => c.method === "POST" && c.url === `${CONNECTIONS_API}/github/lower`)).toBe(true));
  expect(await block.findByRole("link", { name: text("connections.raise") })).toBeTruthy();
});

test("where lowering ends the reading too, the screen asks first and then goes to connect again", async () => {
  const cloud: Connection = { ...gcp, status: "connected", reach: { can: ["Cloud Run: read"] }, access: "write", raise: "vendor", lowerEndsReading: true, write: { reach: { can: ["full"] } } };
  const calls: string[] = [];
  const went: string[] = [];
  vi.stubGlobal("location", { ...window.location, assign: (to: string) => went.push(to) });
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    if (init?.method === "POST") {
      calls.push(url);
      return Promise.resolve({ ok: true, json: () => Promise.resolve({ reconnect: `${CONNECTIONS_API}/gcp/connect` }) });
    }
    return Promise.resolve({ ok: true, json: () => Promise.resolve({ connections: [github, cloud, cloudflare] }) });
  });
  open();
  const block = within(await screen.findByRole("region", { name: text("connections.vendor.gcp") }));
  fireEvent.click(block.getByRole("button", { name: text("connections.lower") }));
  expect(block.getByText(text("connections.lower.ask", { vendor: text("connections.vendor.gcp") }))).toBeTruthy();
  expect(calls).toEqual([]);
  fireEvent.click(block.getByRole("button", { name: text("connections.lower.no") }));
  expect(calls).toEqual([]);
  fireEvent.click(block.getByRole("button", { name: text("connections.lower") }));
  fireEvent.click(block.getByRole("button", { name: text("connections.lower.yes") }));
  await waitFor(() => expect(went).toEqual([`${CONNECTIONS_API}/gcp/connect`]));
  expect(calls).toEqual([`${CONNECTIONS_API}/gcp/lower`]);
});

test("the token in the secret store is not changed here: the button opens the steps", async () => {
  const calls = service([github, gcp, { ...cloudflare, access: "read", raise: "store" }]);
  open();
  const block = within(await screen.findByRole("region", { name: text("connections.vendor.cloudflare") }));
  expect(block.queryByText(text("connections.token.add.1"))).toBeNull();
  fireEvent.click(block.getByRole("button", { name: text("connections.token.add") }));
  expect(block.getByText(text("connections.token.add.why"))).toBeTruthy();
  expect(block.getByText(text("connections.token.add.3"))).toBeTruthy();
  expect(calls.every((c) => c.method === "GET")).toBe(true);
});

test("with a second token in the store, the block is at writing and tells how to remove it", async () => {
  service([github, gcp, { ...cloudflare, access: "write", raise: "store", write: { until: "no end", reach: { can: ["Make the address of an environment: its door (a Worker) and its guest list"] } } }]);
  open();
  const block = within(await screen.findByRole("region", { name: text("connections.vendor.cloudflare") }));
  expect(block.getByText("Make the address of an environment: its door (a Worker) and its guest list")).toBeTruthy();
  fireEvent.click(block.getByRole("button", { name: text("connections.token.remove") }));
  expect(block.getByText(text("connections.token.remove.2"))).toBeTruthy();
});

test("without the settings for writing, the block says the access cannot be raised", async () => {
  service([{ ...reading, raise: "not configured" }, gcp, cloudflare]);
  open();
  const block = within(await screen.findByRole("region", { name: text("connections.vendor.github") }));
  expect(block.getByText(text("connections.raise.notSetUp"))).toBeTruthy();
  expect(block.queryByRole("link", { name: text("connections.raise") })).toBeNull();
});

test("coming back from raising, the screen says the vendor can write now", () => {
  expect(backFrom("?github=raised")).toEqual({ vendor: "github", how: "raised" });
});
