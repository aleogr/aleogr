import { afterEach, expect, test, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { readFileSync } from "node:fs";
import { THEME_KEY, ThemeProvider } from "../theme/ThemeProvider";
import { scheme } from "../theme/scheme";
import { CONNECTIONS_API, CONNECTIONS_PATH, type Connection } from "./Connections";
import { Console, PREFERENCES_PATH, SESSION_PATH, SIGN_OUT_PATH, endedPath } from "./Console";
import { COLLAPSED_KEY, PLACES } from "./Frame";

afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) =>
  en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));

// The service of the test: the session, the connections, and every call.
function service(session: () => Promise<{ ok: boolean }>, connections: Connection[] = []) {
  const calls: { url: string; method: string }[] = [];
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    calls.push({ url, method: init?.method ?? "GET" });
    if (url === SESSION_PATH) return session();
    return Promise.resolve({ ok: true, json: () => Promise.resolve({ connections }) });
  });
  return calls;
}
const signedIn = () =>
  Promise.resolve({ ok: true, json: () => Promise.resolve({ signedIn: true, doorkeeper: "google", since: "2026-01-01T09:00:00Z" }) });

function open(path = "/console/projects/loja", search = "") {
  const left: string[] = [];
  render(
    <I18nProvider>
      <ThemeProvider>
        <Console path={path} search={search} leave={(to) => left.push(to)} />
      </ThemeProvider>
    </I18nProvider>,
  );
  return left;
}

const places = () => within(screen.getByRole("navigation", { name: en["frame.places"] }));
const path = () => within(screen.getByRole("navigation", { name: en["frame.path"] }));

test("with a session the console opens on the Overview", async () => {
  service(signedIn);
  const left = open("/console");
  expect(await screen.findByRole("heading", { name: en["place.overview"] })).toBeTruthy();
  expect(left).toEqual([]);
});

test("nothing of the console shows, and nothing else is asked, before the service confirms the session", async () => {
  let answer: (v: { ok: boolean }) => void = () => {};
  const calls = service(() => new Promise((resolve) => (answer = resolve)));
  open("/console");
  expect(document.body.textContent).toBe("");
  expect(calls.map((c) => c.url)).toEqual([SESSION_PATH]);
  answer({ ok: true });
  expect(await screen.findByRole("heading", { name: en["place.overview"] })).toBeTruthy();
});

test("without a session it leaves for the presentation, with the way back", async () => {
  const calls = service(() => Promise.resolve({ ok: false }));
  const left = open("/console/projects/loja");
  await waitFor(() => expect(left).toEqual(["/?signin=ended&next=%2Fconsole%2Fprojects%2Floja"]));
  expect(document.body.textContent).toBe("");
  expect(calls.map((c) => c.url)).toEqual([SESSION_PATH]);
});

test("when the service does not answer it leaves too", async () => {
  service(() => Promise.reject(new Error("offline")));
  const left = open("/console");
  await waitFor(() => expect(left).toEqual([endedPath("/console")]));
});

test("the navigation has the places across projects, in order, and each one opens", async () => {
  service(signedIn);
  open("/console");
  await screen.findByRole("heading", { name: en["place.overview"] });
  // The first link is the name of the product, which leads to the Overview.
  const [home, ...links] = places().getAllByRole("link");
  expect(home.getAttribute("href")).toBe("/console");
  expect(home.getAttribute("aria-label")).toBe(text("frame.home", { name: en["app.name"], kind: en["app.kind"] }));
  expect(links.map((l) => l.textContent)).toEqual([
    en["place.overview"],
    en["place.tasks"],
    en["place.platform"],
    en["place.domain"],
    en["place.notManaged"],
    en["place.costs"],
    en["connections.title"],
  ]);
  expect(links.map((l) => l.getAttribute("href"))).toEqual(PLACES.map((p) => p.path));

  for (const place of PLACES) {
    document.body.innerHTML = "";
    open(place.path);
    const title = en[place.text];
    expect(await screen.findByRole("heading", { name: title, level: 1 })).toBeTruthy();
    // The current place is the highlighted one, and the only one.
    const current = places()
      .getAllByRole("link")
      .filter((l) => l.getAttribute("aria-current") === "page");
    expect(current.map((l) => l.textContent)).toEqual([title]);
    expect(path().getByRole("listitem", { current: "page" }).textContent).toBe(title);
  }
});

test("below the Overview the path leads back", async () => {
  service(signedIn);
  open("/console/projects/loja/uat/acme");
  expect(await screen.findByRole("heading", { name: en["place.unknown"] })).toBeTruthy();
  const back = path().getByRole("link", { name: en["place.overview"] });
  expect(back.getAttribute("href")).toBe("/console");
  // The narrow screen's way up leads to the same place.
  const up = path().getByRole("link", { name: text("frame.back", { place: en["place.overview"] }) });
  expect(up.getAttribute("href")).toBe("/console");
  // No place of the navigation is highlighted.
  expect(places().getAllByRole("link").some((l) => l.getAttribute("aria-current"))).toBe(false);
});

test("the top bar leads to Preferences, which is not in the navigation", async () => {
  service(signedIn);
  open("/console");
  await screen.findByRole("heading", { name: en["place.overview"] });
  const link = screen.getByRole("link", { name: en["preferences.title"] });
  expect(link.getAttribute("href")).toBe(PREFERENCES_PATH);
  expect(places().queryByText(en["preferences.title"])).toBeNull();
});

test("the menu button opens the navigation as a panel, and it closes again", async () => {
  service(signedIn);
  open("/console");
  await screen.findByRole("heading", { name: en["place.overview"] });
  const menu = screen.getByRole("button", { name: en["frame.menu"] });
  expect(menu.getAttribute("aria-expanded")).toBe("false");
  fireEvent.click(menu);
  expect(menu.getAttribute("aria-expanded")).toBe("true");
  expect(document.querySelector(".frame-open")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: en["frame.close"] }));
  expect(menu.getAttribute("aria-expanded")).toBe("false");
  expect(document.querySelector(".frame-open")).toBeNull();
  // Escape closes it.
  fireEvent.click(menu);
  fireEvent.keyDown(window, { key: "Escape" });
  expect(document.querySelector(".frame-open")).toBeNull();
  // Touching outside the panel closes it too.
  fireEvent.click(menu);
  fireEvent.click(document.querySelector(".frame-scrim")!);
  expect(document.querySelector(".frame-open")).toBeNull();
});

test("the navigation collapses to its icons and opens again, and the choice is remembered", async () => {
  window.localStorage.clear();
  service(signedIn);
  const first = render(
    <I18nProvider>
      <ThemeProvider>
        <Console path="/console" search="" leave={() => {}} />
      </ThemeProvider>
    </I18nProvider>,
  );
  await screen.findByRole("heading", { name: en["place.overview"] });
  const button = screen.getByRole("button", { name: en["frame.collapse"] });
  expect(button.getAttribute("aria-expanded")).toBe("true");
  expect(document.querySelector(".frame-collapsed")).toBeNull();
  fireEvent.click(button);
  expect(document.querySelector(".frame-collapsed")).toBeTruthy();
  expect(window.localStorage.getItem(COLLAPSED_KEY)).toBe("collapsed");
  const expand = screen.getByRole("button", { name: en["frame.expand"] });
  expect(expand.getAttribute("aria-expanded")).toBe("false");
  // The names of the places stay for who cannot see, and show when pointed at.
  const overview = places().getByRole("link", { name: en["place.overview"] });
  expect(overview.getAttribute("title")).toBe(en["place.overview"]);
  first.unmount();

  // Opened again, it is still collapsed; expanding is remembered too.
  open("/console");
  await screen.findByRole("heading", { name: en["place.overview"] });
  expect(document.querySelector(".frame-collapsed")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: en["frame.expand"] }));
  expect(document.querySelector(".frame-collapsed")).toBeNull();
  expect(window.localStorage.getItem(COLLAPSED_KEY)).toBe("open");
  expect(places().getByRole("link", { name: en["place.overview"] }).getAttribute("title")).toBeNull();
  window.localStorage.clear();
});

test("the top bar switches between the light and the dark theme, and the choice is remembered", async () => {
  window.localStorage.clear();
  service(signedIn);
  open("/console");
  await screen.findByRole("heading", { name: en["place.overview"] });
  expect(document.documentElement.dataset.theme).toBe("light");
  fireEvent.click(screen.getByRole("button", { name: en["frame.theme.dark"] }));
  expect(document.documentElement.dataset.theme).toBe("dark");
  expect(window.localStorage.getItem(THEME_KEY)).toBe("dark");
  fireEvent.click(screen.getByRole("button", { name: en["frame.theme.light"] }));
  expect(document.documentElement.dataset.theme).toBe("light");
  expect(window.localStorage.getItem(THEME_KEY)).toBe("light");
  expect(screen.getByRole("button", { name: en["frame.theme.dark"] })).toBeTruthy();
  window.localStorage.clear();
});

test("the icon of the page is the mark of the product, in its color", () => {
  const icon = readFileSync("public/favicon.svg", "utf8");
  const page = readFileSync("index.html", "utf8");
  expect(page).toContain('<link rel="icon" type="image/svg+xml" href="/favicon.svg" />');
  expect(icon).toContain(`fill="${scheme(false).primary}"`);
  expect(icon).toContain(`fill="${scheme(false).onPrimary}"`);
  expect(icon).toContain(`>${en["app.name"].charAt(0)}</text>`);
});

test("the top bar says when it was read and reads again on request", async () => {
  const calls = service(signedIn);
  open("/console");
  expect(await screen.findByText(/^Read at /)).toBeTruthy();
  const before = calls.filter((c) => c.url === CONNECTIONS_API).length;
  fireEvent.click(screen.getByRole("button", { name: en["frame.again"] }));
  await waitFor(() => expect(calls.filter((c) => c.url === CONNECTIONS_API).length).toBe(before + 1));
});

test("reading again says so while it reads, even when nothing on the screen changes", async () => {
  service(signedIn);
  open("/console");
  await screen.findByText(/^Read at /);
  expect(screen.queryByText(en["frame.reading"])).toBeNull();
  const button = screen.getByRole("button", { name: en["frame.again"] });
  fireEvent.click(button);
  // The answer comes at once: the sign stays long enough to be seen.
  expect(screen.getByRole("status").textContent).toBe(en["frame.reading"]);
  await new Promise((r) => setTimeout(r, 200));
  expect(screen.getByRole("status").textContent).toBe(en["frame.reading"]);
  await waitFor(() => expect(screen.getByRole("status").textContent).toBe(""), { timeout: 2000 });
  expect(screen.getByText(/^Read at /)).toBeTruthy();
});

test("a connection that is down warns on every screen and points to Connections", async () => {
  const expired: Connection = { family: "cloud", vendor: "gcp", status: "expired", lastError: { what: "ended", when: "2026-01-01T10:00:00Z" } };
  const fine: Connection = { family: "repository", vendor: "github", status: "connected" };
  const never: Connection = { family: "dns", vendor: "cloudflare", status: "not connected" };
  service(signedIn, [fine, expired, never]);
  open("/console/domain");
  const warning = within(await screen.findByRole("alert"));
  expect(warning.getByText(new RegExp("^" + text("frame.warning.expired", { vendor: "Google Cloud" })))).toBeTruthy();
  expect(warning.getByText(/Since /)).toBeTruthy();
  // Only what is down warns: not what is fine, nor what was never connected.
  expect(warning.queryByText(/GitHub/)).toBeNull();
  expect(warning.queryByText(/Cloudflare/)).toBeNull();
  expect(warning.getByRole("link", { name: en["frame.warning.link"] }).getAttribute("href")).toBe(CONNECTIONS_PATH);
});

test("with every connection fine, or none made, there is no warning", async () => {
  service(signedIn, [
    { family: "repository", vendor: "github", status: "connected" },
    { family: "cloud", vendor: "gcp", status: "not connected" },
  ]);
  open("/console");
  expect(await screen.findByText(/^Read at /)).toBeTruthy();
  expect(screen.queryByRole("alert")).toBeNull();
});

test("Connections opens inside the frame, with who is signed in, reading the connections once", async () => {
  const calls = service(signedIn, [{ family: "cloud", vendor: "gcp", status: "not connected" }]);
  open(CONNECTIONS_PATH);
  expect(await screen.findByRole("heading", { name: en["connections.title"], level: 1 })).toBeTruthy();
  expect(await screen.findByText(en["connections.signedIn.google"])).toBeTruthy();
  expect(await screen.findByText(en["connections.status.not connected"])).toBeTruthy();
  expect(calls.filter((c) => c.url === CONNECTIONS_API).length).toBe(1);
});

test("Sign out on Preferences ends the session at the service and leaves for the root", async () => {
  const calls = service(signedIn);
  const left = open(PREFERENCES_PATH);
  expect(await screen.findByRole("heading", { name: en["preferences.title"] })).toBeTruthy();
  screen.getByRole("button", { name: en["signout"] }).click();
  await waitFor(() => expect(left).toEqual(["/"]));
  expect(calls).toContainEqual({ url: SIGN_OUT_PATH, method: "POST" });
});

test("Costs opens inside the frame, and reading again reads the costs again", async () => {
  const calls = service(signedIn);
  open("/console/costs");
  expect(await screen.findByRole("heading", { name: en["costs.title"], level: 1 })).toBeTruthy();
  expect(places().getByRole("link", { name: en["place.costs"] }).getAttribute("aria-current")).toBe("page");
  await waitFor(() => expect(calls.filter((c) => c.url === "/api/cloud/costs").length).toBe(1));
  fireEvent.click(screen.getByRole("button", { name: en["frame.again"] }));
  await waitFor(() => expect(calls.filter((c) => c.url === "/api/cloud/costs").length).toBe(2));
  expect(calls.filter((c) => c.url === CONNECTIONS_API).length).toBe(2);
});

test("the Overview opens at /console, and reading again reads its three readings again", async () => {
  const calls = service(signedIn);
  open("/console");
  expect(await screen.findByRole("heading", { name: en["place.overview"], level: 1 })).toBeTruthy();
  expect(screen.getByRole("heading", { name: en["overview.projects"], level: 2 })).toBeTruthy();
  const read = (url: string) => calls.filter((c) => c.url === url).length;
  await waitFor(() => expect(["/api/projects", "/api/cloud", "/api/cloud/costs"].map(read)).toEqual([1, 1, 1]));
  fireEvent.click(screen.getByRole("button", { name: en["frame.again"] }));
  await waitFor(() => expect(["/api/projects", "/api/cloud", "/api/cloud/costs"].map(read)).toEqual([2, 2, 2]));
});

test("the screen of an environment opens inside the frame, with a path that leads back", async () => {
  service(signedIn);
  open("/console/projects/loja/uat");
  expect(await screen.findByRole("heading", { name: "uat", level: 1 })).toBeTruthy();
  const path = within(screen.getByRole("navigation", { name: en["frame.path"] }));
  expect(path.getByRole("link", { name: en["place.overview"] }).getAttribute("href")).toBe("/console");
  expect(path.getByRole("link", { name: "loja" }).getAttribute("href")).toBe("/console/projects/loja");
});

test("the screen of a project opens inside the frame, with a path that leads back", async () => {
  service(signedIn);
  open("/console/projects/loja");
  expect(await screen.findByRole("heading", { name: "loja", level: 1 })).toBeTruthy();
  const path = within(screen.getByRole("navigation", { name: en["frame.path"] }));
  expect(path.getByRole("link", { name: en["place.overview"] }).getAttribute("href")).toBe("/console");
  expect(path.getByRole("list").querySelector('[aria-current="page"]')?.textContent).toBe("loja");
});

test("the screen of a resource opens inside the frame, under where it sits", async () => {
  service(signedIn);
  open("/console/projects/loja/uat/resource", "?box=aleogr-uat-loja-c2d3&id=projects%2Fx%2Fservices%2Floja-api");
  expect(await screen.findByRole("heading", { name: "loja-api", level: 1 })).toBeTruthy();
  const path = within(screen.getByRole("navigation", { name: en["frame.path"] }));
  expect(path.getByRole("link", { name: "loja" }).getAttribute("href")).toBe("/console/projects/loja");
  expect(path.getByRole("link", { name: "uat" }).getAttribute("href")).toBe("/console/projects/loja/uat");
  expect(path.getByRole("list").querySelector('[aria-current="page"]')?.textContent).toBe("loja-api");
});

test("a resource that is not managed sits under Not managed", async () => {
  service(signedIn);
  open("/console/not-managed/resource", "?box=by-hand&id=projects%2Fx%2Fservices%2Fhandmade");
  expect(await screen.findByRole("heading", { name: "handmade", level: 1 })).toBeTruthy();
  const path = within(screen.getByRole("navigation", { name: en["frame.path"] }));
  expect(path.getByRole("link", { name: en["place.notManaged"] }).getAttribute("href")).toBe("/console/not-managed");
});

test("Not managed opens its own screen inside the frame", async () => {
  service(signedIn);
  open("/console/not-managed");
  expect(await screen.findByRole("heading", { name: en["place.notManaged"], level: 1 })).toBeTruthy();
  expect(await screen.findByText(en["notManaged.about"])).toBeTruthy();
});

test("Domain opens its own screen, and a record sits under it in the path", async () => {
  service(signedIn);
  open("/console/domain");
  expect(await screen.findByRole("heading", { name: en["place.domain"], level: 1 })).toBeTruthy();
  expect(await screen.findByText(en["domain.about"])).toBeTruthy();
});

test("the path of a DNS record leads back to Domain", async () => {
  service(signedIn);
  open("/console/domain/record", "?id=m1&name=www.loja.com.br");
  expect(await screen.findByRole("heading", { name: "www.loja.com.br", level: 1 })).toBeTruthy();
  expect(path().getByRole("link", { name: en["place.domain"] }).getAttribute("href")).toBe("/console/domain");
  expect(path().getByText("www.loja.com.br", { selector: '[aria-current="page"]' })).toBeTruthy();
});

test("Shared platform opens its own screen, and its resources sit under it in the path", async () => {
  service(signedIn);
  open("/console/platform");
  expect(await screen.findByRole("heading", { name: en["place.platform"], level: 1 })).toBeTruthy();
  expect(await screen.findByText(en["platform.none.holds"])).toBeTruthy();
});

test("the path of a resource of the platform leads back to Shared platform", async () => {
  service(signedIn);
  open("/console/platform/resource", "?box=b&id=x%2Fthe-instance");
  expect(await screen.findByRole("heading", { name: "the-instance", level: 1 })).toBeTruthy();
  expect(path().getByRole("link", { name: en["place.platform"] }).getAttribute("href")).toBe("/console/platform");
});
