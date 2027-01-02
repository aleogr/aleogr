import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { AutomationPart, PROPOSAL_KEY, ProposeAutomation, automationApi, automationAsked, automationPath, type AutomationAnswer } from "./Automation";
import { type Connection } from "./Connections";
import { PROJECTS_API } from "./Overview";

beforeEach(() => window.sessionStorage.clear());
afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) =>
  en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));

const NOW = "8b41d07".padEnd(40, "0");
const OLD = "3f9c2a1".padEnd(40, "0");
const API = automationApi("example-org", "loja");
const pieces = (tests: "missing" | "current" | "behind", site: "missing" | "present"): AutomationAnswer["pieces"] => [
  { key: "tests", path: ".github/workflows/tests.yml", state: tests, pinned: tests === "missing" ? undefined : tests === "current" ? NOW : OLD },
  { key: "container", path: ".devcontainer/devcontainer.json", state: site },
  { key: "component", component: "web", kind: "service", stack: "go", path: "web", state: "present" },
  { key: "component", component: "site", kind: "static", path: "site", state: site },
];
const missing: AutomationAnswer = {
  pieces: pieces("missing", "missing"),
  commit: NOW,
  paths: [".devcontainer/devcontainer.json", ".github/workflows/tests.yml", "site/Dockerfile", "site/public/index.html"],
};
const fine: AutomationAnswer = { pieces: pieces("current", "present"), commit: NOW, paths: [] };
const behind: AutomationAnswer = { pieces: pieces("behind", "present"), commit: NOW, paths: [".github/workflows/tests.yml"] };

const published: AutomationAnswer = {
  pieces: [...(pieces("current", "present") ?? []), { key: "publish", environment: "dev", path: ".github/workflows/publish-dev.yml", state: "missing" }],
  commit: NOW,
  paths: [".github/workflows/publish-dev.yml"],
  cloud: true,
};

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

function part(answer: AutomationAnswer | null) {
  service({ [API]: () => (answer ? { body: answer } : { status: 502 }) });
  render(
    <I18nProvider>
      <AutomationPart project="loja" owner="example-org" name="loja" />
    </I18nProvider>,
  );
}
const cells = (name: string | RegExp) =>
  within(screen.getByRole("rowheader", { name }).closest("tr")!)
    .getAllByRole("cell")
    .map((c) => c.textContent);

test("the address of a proposal says its project", () => {
  expect(automationAsked("/console/automation/loja")).toBe("loja");
  expect(automationAsked("/console/projects/loja/automation")).toBeNull();
  expect(automationAsked("/console/automation/loja/x")).toBeNull();
  expect(automationPath("loja")).toBe("/console/automation/loja");
});

test("each piece says whether it is in the repository, and what is missing can be proposed", async () => {
  part(missing);
  await screen.findByRole("table");
  expect(screen.getByRole("heading", { name: en["automation.title"], level: 2 })).toBeTruthy();
  expect(cells(/^Tests/)).toEqual([en["automation.state.missing"]]);
  expect(screen.getByRole("rowheader", { name: /^Tests/ }).textContent).toContain(".github/workflows/tests.yml · " + en["automation.piece.tests.about"]);
  expect(cells(/^First files of web/)).toEqual([en["automation.state.present"]]);
  expect(screen.getByRole("rowheader", { name: /^First files of web/ }).textContent).toContain("Service · go · web/");
  expect(cells(/^First files of site/)).toEqual([en["automation.state.missing"]]);
  expect(screen.getByText(text("automation.foot.missing", { count: 3, total: 4 }))).toBeTruthy();
  const propose = screen.getByRole("link", { name: en["automation.propose"] }) as HTMLAnchorElement;
  expect(propose.getAttribute("href")).toBe("/console/automation/loja");
});

test("an environment in the cloud that takes the newest version has its publication as a piece", async () => {
  part(published);
  await screen.findByRole("table");
  expect(cells(/^Publication of dev/)).toEqual([en["automation.state.missing"]]);
  expect(screen.getByRole("rowheader", { name: /^Publication of dev/ }).textContent).toContain(
    ".github/workflows/publish-dev.yml · " + en["automation.piece.publish.about"],
  );
  expect(screen.queryByText(en["automation.cloud.unread"])).toBeNull();
  expect(screen.getByRole("link", { name: en["automation.propose"] })).toBeTruthy();
});

test("without the cloud the part says that publications are not told", async () => {
  part({ ...fine, cloud: false });
  await screen.findByRole("table");
  expect(screen.getByText(en["automation.cloud.unread"])).toBeTruthy();
});

test("up to date, nothing is offered", async () => {
  part(fine);
  await screen.findByRole("table");
  expect(cells(/^Tests/)[0]).toBe(en["automation.state.current"] + text("automation.pinned.current", { commit: "8b41d07" }));
  expect(screen.getByText(en["automation.foot.fine"])).toBeTruthy();
  expect(screen.queryByRole("link")).toBeNull();
});

test("tests that are behind say where they point, and the update can be proposed", async () => {
  part(behind);
  await screen.findByRole("table");
  expect(cells(/^Tests/)[0]).toBe(en["automation.state.behind"] + text("automation.pinned.behind", { old: "3f9c2a1", commit: "8b41d07" }));
  expect(screen.getByText(en["automation.foot.behind"])).toBeTruthy();
  expect(screen.getByRole("link", { name: en["automation.propose.update"] })).toBeTruthy();
});

test("a proposal that waits shows its pull request and its task, and no button to propose", async () => {
  part({ ...missing, proposed: { branch: "aleogr/automation-t-1", name: "Pull request #12", link: "https://github.example/example-org/loja/pull/12", task: "t-1", at: "2026-01-14T16:41:00Z" } });
  await screen.findByRole("table");
  const pull = screen.getByRole("link", { name: "Pull request #12" });
  expect(pull.getAttribute("href")).toBe("https://github.example/example-org/loja/pull/12");
  expect(pull.getAttribute("target")).toBe("_blank");
  expect(screen.getByRole("link", { name: en["automation.task.see"] }).getAttribute("href")).toBe("/console/tasks/t-1");
  expect(screen.queryByRole("link", { name: en["automation.propose"] })).toBeNull();
  cleanup();
  // The notebook no longer has the task: the branch is what is said.
  part({ ...missing, proposed: { branch: "aleogr/automation-t-1" } });
  await screen.findByRole("table");
  expect(screen.getByText(new RegExp(text("automation.foot.proposed.branch", { branch: "aleogr/automation-t-1" }).replace(/\./g, "\\.")))).toBeTruthy();
});

test("a project the automation has no piece for says why, and a failed reading says so", async () => {
  part({ pieces: [], paths: [], problem: "component api: there is no piece for the language \"rust\" yet" });
  expect(await screen.findByText(/there is no piece for the language/)).toBeTruthy();
  expect(screen.queryByRole("table")).toBeNull();
  cleanup();
  part(null);
  expect((await screen.findByRole("alert")).textContent).toBe(en["overview.unread.failed"]);
});

test("a reading that failed says what the service said of it, and reads again when asked", async () => {
  let failing = true;
  const calls = service({
    [API]: () => (failing ? { status: 424, body: { error: "unavailable", detail: "in dev, Cloud Run services could not be read (503)" } } : { body: published }),
  });
  render(
    <I18nProvider>
      <AutomationPart project="loja" owner="example-org" name="loja" />
    </I18nProvider>,
  );
  expect((await screen.findByRole("alert")).textContent).toBe(`${en["overview.unread.failed"]}: in dev, Cloud Run services could not be read (503)`);
  failing = false;
  fireEvent.click(screen.getByRole("button", { name: en["automation.again"] }));
  expect(await screen.findByRole("table")).toBeTruthy();
  expect(screen.queryByRole("alert")).toBeNull();
  expect(calls.length).toBe(2);
});

const github = (more: Partial<Connection> = {}): Connection => ({ family: "repository", vendor: "github", status: "connected", account: "example-org", access: "read", raise: "vendor", ...more });
const projects = {
  projects: [{ repository: { owner: "example-org", name: "loja", link: "https://github.example/example-org/loja" }, file: { found: true, valid: true, content: { name: "loja" } } }],
};
const plan = {
  name: "Propose the automation",
  before: [
    { what: "Write .github/workflows/tests.yml", where: "GitHub · example-org/loja, a new branch" },
    { what: "Open a pull request to the main line, for you to merge", where: "GitHub · example-org/loja" },
  ],
  steps: ["a", "b", "c", "d", "e"],
  needs: [{ vendor: "github", write: true }],
};
function propose(answers: Parameters<typeof service>[0], search = "") {
  const calls = service({ [PROJECTS_API]: () => ({ body: projects }), [API]: () => ({ body: missing }), "POST /api/tasks/plan": () => ({ body: plan }), ...answers });
  const leave = vi.fn();
  render(
    <I18nProvider>
      <ProposeAutomation project="loja" connections={[github()]} search={search} leave={leave} />
    </I18nProvider>,
  );
  return { calls, leave };
}
const wanted = JSON.stringify({ kind: "automation", input: { owner: "example-org", name: "loja", project: "loja", paths: missing.paths } });

test("before it starts the screen shows what will be written, the cost and the access, and Start starts the task", async () => {
  const { calls, leave } = propose({ "POST /api/tasks": () => ({ status: 201, body: { id: "t-9" } }) });
  expect(await screen.findByText("Write .github/workflows/tests.yml")).toBeTruthy();
  expect(screen.getByRole("heading", { name: en["automation.before.title"], level: 1 })).toBeTruthy();
  expect(screen.getByText(en["automation.before.not"])).toBeTruthy();
  expect(screen.getByText(en["new.access.raised"])).toBeTruthy();
  expect(screen.getAllByText(en["new.cost.none"]).length).toBe(3);
  expect(calls.find((c) => c.url === "/api/tasks/plan")!.body).toBe(wanted);
  expect(calls.some((c) => c.url === "/api/tasks")).toBe(false);
  expect(screen.getByRole("link", { name: en["automation.cancel"] }).getAttribute("href")).toBe("/console/projects/loja");
  fireEvent.click(screen.getByRole("button", { name: en["automation.start"] }));
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t-9"));
  expect(calls.find((c) => c.url === "/api/tasks")!.body).toBe(wanted);
});

test("without the access to write, Start raises it and the task starts on the way back with what was shown", async () => {
  const first = propose({ "POST /api/tasks": () => ({ status: 409, body: { error: "needs write" } }) });
  fireEvent.click(await screen.findByRole("button", { name: en["automation.start"] }));
  await waitFor(() =>
    expect(first.leave).toHaveBeenCalledWith(`/api/connections/github/raise?for=task&back=${encodeURIComponent("/console/automation/loja")}`),
  );
  expect(JSON.parse(window.sessionStorage.getItem(PROPOSAL_KEY)!)).toEqual({ project: "loja", sent: wanted });
  cleanup();
  // Meanwhile the repository changed: what starts is still what was shown.
  const back = propose({ [API]: () => ({ body: behind }), "POST /api/tasks": () => ({ status: 201, body: { id: "t-10" } }) }, "?github=raised");
  await waitFor(() => expect(back.leave).toHaveBeenCalledWith("/console/tasks/t-10"));
  expect(back.calls.find((c) => c.url === "/api/tasks")!.body).toBe(wanted);
  expect(window.sessionStorage.getItem(PROPOSAL_KEY)).toBeNull();
});

test("an access that was not raised starts nothing and says so", async () => {
  window.sessionStorage.setItem(PROPOSAL_KEY, JSON.stringify({ project: "loja", sent: wanted }));
  const { calls } = propose({}, "?github=cancelled");
  expect(await screen.findByText(en["automation.failed.cancelled"])).toBeTruthy();
  expect(calls.some((c) => c.url === "/api/tasks")).toBe(false);
  expect(window.sessionStorage.getItem(PROPOSAL_KEY)).toBeNull();
});

test("with nothing to propose, or a proposal that waits, there is no Start", async () => {
  propose({ [API]: () => ({ body: fine }) });
  expect(await screen.findByText(en["automation.before.nothing"])).toBeTruthy();
  expect(screen.queryByRole("button", { name: en["automation.start"] })).toBeNull();
  expect(screen.getByRole("link", { name: en["automation.back"] })).toBeTruthy();
  cleanup();
  propose({ [API]: () => ({ body: { ...missing, proposed: { branch: "aleogr/automation-t-1" } } }) });
  expect(await screen.findByText(en["automation.before.waiting"])).toBeTruthy();
  expect(screen.queryByRole("button", { name: en["automation.start"] })).toBeNull();
  cleanup();
  propose({ [PROJECTS_API]: () => ({ body: { projects: [] } }) });
  expect((await screen.findByRole("alert")).textContent).toBe(en["automation.before.none"]);
});

test("a task that is refused says why and nothing leaves the screen", async () => {
  const { leave } = propose({ "POST /api/tasks": () => ({ status: 400, body: { detail: "too many files for one proposal" } }) });
  fireEvent.click(await screen.findByRole("button", { name: en["automation.start"] }));
  expect((await screen.findByText(/too many files for one proposal/)).textContent).toContain(en["automation.failed.invalid"]);
  expect(leave).not.toHaveBeenCalled();
});

test("when another task works on the project the screen names it and leads to it", async () => {
  propose({ "POST /api/tasks": () => ({ status: 409, body: { error: "held", task: { id: "t-1", name: "Add tenant acme", state: "running", project: "loja" } } }) });
  fireEvent.click(await screen.findByRole("button", { name: en["automation.start"] }));
  expect((await screen.findByRole("alert")).textContent).toContain(en["starting.failed.held"].replace("{what}", "loja"));
  expect(screen.getByRole("link", { name: en["starting.failed.held.open"].replace("{name}", "Add tenant acme") }).getAttribute("href")).toBe("/console/tasks/t-1");
});
