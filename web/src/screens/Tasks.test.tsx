import { afterEach, expect, test, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { ThemeProvider } from "../theme/ThemeProvider";
import { Console, SESSION_PATH } from "./Console";
import { TASKS_API, TASKS_PATH, TaskScreen, Tasks, taskAsked, taskPath, type Task, type TaskCounts } from "./Tasks";

afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) =>
  en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));

const step = (name: string, state: Task["steps"][number]["state"], more: Record<string, unknown> = {}) => ({ name, state, made: [], ...more });
const task = (id: string, state: Task["state"], more: Partial<Task> = {}): Task => ({
  id,
  kind: "initialize",
  name: "Initialize",
  project: "loja",
  environment: "uat",
  state,
  steps: [step("Create the box", "done"), step("Create the service", state === "done" ? "done" : state === "stopped" ? "stopped" : "running"), step("Point the address", state === "done" ? "done" : "to come")],
  at: state === "done" ? 2 : 1,
  started: "2026-01-01T09:00:00Z",
  ended: state === "done" ? "2026-01-01T09:02:05Z" : undefined,
  continued: 0,
  ...more,
});
const running = task("t-run", "running");
const stopped = task("t-stop", "stopped", { reason: "The vendor refused \"Create the service\".", started: "2026-01-01T08:00:00Z", ended: "2026-01-01T08:01:30Z" });
const done = task("t-done", "done", { name: "New project", environment: undefined, project: "acme", started: "2025-12-31T09:00:00Z", ended: "2025-12-31T09:00:40Z" });

type Call = { url: string; method: string; body?: string };
// The service of the test: what it answers for each address, and every call.
function service(answers: Record<string, () => { status?: number; body?: unknown }>) {
  const calls: Call[] = [];
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    calls.push({ url, method: init?.method ?? "GET", body: init?.body as string | undefined });
    const key = (init?.method ?? "GET") === "GET" ? url : `${init?.method} ${url}`;
    const { status = 200, body = {} } = (answers[key] ?? answers[url.split("?")[0]] ?? (() => ({ status: 404 })))();
    return Promise.resolve({ ok: status >= 200 && status < 300, status, json: () => Promise.resolve(body) });
  });
  return calls;
}
const list = (tasks: Task[], more: Record<string, unknown> = {}) => () => ({
  body: { tasks, running: tasks.filter((x) => x.state === "running").length, needYou: tasks.filter((x) => x.state === "stopped").length, kept: "notebook", ...more },
});
const open = (props: Parameters<typeof Tasks>[0] = {}) =>
  render(
    <I18nProvider>
      <Tasks every={60000} {...props} />
    </I18nProvider>,
  );
const openOne = (id: string, every = 60000) =>
  render(
    <I18nProvider>
      <TaskScreen id={id} every={every} />
    </I18nProvider>,
  );
const part = (name: string) => within(screen.getByRole("region", { name: new RegExp("^" + name) }));

test("the address of a task names it, and only a task", () => {
  expect(taskPath("20260101t090000-ab12")).toBe("/console/tasks/20260101t090000-ab12");
  expect(taskAsked("/console/tasks/20260101t090000-ab12")).toBe("20260101t090000-ab12");
  expect(taskAsked(TASKS_PATH)).toBeNull();
  expect(taskAsked("/console/tasks/a/b")).toBeNull();
});

test("before the first task the screen says what starts one, and shows no history", async () => {
  service({ [TASKS_API]: list([]) });
  open();
  expect(await screen.findByText(en["tasks.never"])).toBeTruthy();
  expect(screen.queryByRole("heading", { name: new RegExp(en["tasks.history"]) })).toBeNull();
  expect(screen.queryByRole("heading", { name: en["tasks.test"] })).toBeNull();
});

test("Now lists what needs the operator first, then what runs, each with its progress", async () => {
  const counts: TaskCounts[] = [];
  service({ [TASKS_API]: list([running, stopped, done]) });
  open({ onCounts: (c) => counts.push(c) });
  await screen.findByRole("heading", { name: new RegExp(en["tasks.history"]) });
  const now = part(en["tasks.now"]);
  expect(await now.findByText(text("tasks.summary", { needYou: 1, running: 1 }))).toBeTruthy();
  const lines = now.getAllByRole("listitem");
  expect(lines).toHaveLength(2);
  // The stopped one: its reason, Continue, and the way to its screen.
  const first = within(lines[0]);
  expect(first.getByText(en["tasks.state.stopped"])).toBeTruthy();
  expect(first.getByText(stopped.reason!)).toBeTruthy();
  expect(first.getByRole("button", { name: en["tasks.continue"] })).toBeTruthy();
  expect(first.getByRole("link", { name: "Initialize · uat · loja" }).getAttribute("href")).toBe("/console/tasks/t-stop");
  expect(first.getByText(text("tasks.step.of", { n: 2, total: 3, name: "Create the service" }))).toBeTruthy();
  expect(first.getByRole("img", { name: text("tasks.progress", { done: 1, total: 3 }) })).toBeTruthy();
  // The running one has no button.
  const second = within(lines[1]);
  expect(second.getByText(en["tasks.state.running"])).toBeTruthy();
  expect(second.queryByRole("button")).toBeNull();
  expect(counts.at(-1)).toEqual({ running: 1, needYou: 1 });
});

test("with nothing running and nothing stopped, Now is one line", async () => {
  service({ [TASKS_API]: list([done]) });
  open();
  expect(await screen.findByText(en["tasks.nothing"])).toBeTruthy();
});

test("the history shows what ended, newest first, and filters by project and by result", async () => {
  service({ [TASKS_API]: list([running, stopped, done], { more: true }) });
  open();
  await screen.findByRole("heading", { name: new RegExp(en["tasks.history"]) });
  const history = part(en["tasks.history"]);
  await history.findByRole("table");
  const rows = () => history.getAllByRole("row").slice(1).map((r) => within(r).getAllByRole("cell").map((c) => c.textContent));
  expect(rows()).toEqual([
    ["Initialize", "uat · loja", en["tasks.result.stopped"], expect.any(String), text("tasks.took.minutes", { m: 1, s: 30 })],
    ["New project", "acme", en["tasks.result.done"], expect.any(String), text("tasks.took.seconds", { s: 40 })],
  ]);
  expect(history.getByText(text("tasks.shown", { shown: 2, total: 2 }), { exact: false })).toBeTruthy();

  fireEvent.change(history.getByLabelText(en["tasks.filter.result"]), { target: { value: "done" } });
  expect(rows().map((r) => r[0])).toEqual(["New project"]);
  expect(history.getByText(text("tasks.shown", { shown: 1, total: 2 }), { exact: false })).toBeTruthy();
  fireEvent.change(history.getByLabelText(en["tasks.filter.result"]), { target: { value: "" } });
  fireEvent.change(history.getByLabelText(en["tasks.filter.project"]), { target: { value: "loja" } });
  expect(rows().map((r) => r[0])).toEqual(["Initialize"]);
});

test("Show older asks the service for more", async () => {
  const calls = service({ [TASKS_API]: list([done], { more: true }) });
  open();
  fireEvent.click(await screen.findByRole("button", { name: en["tasks.older"] }));
  await waitFor(() => expect(calls.map((c) => c.url)).toContain(`${TASKS_API}?limit=100`));
});

test("Continue asks the service and reads the list again", async () => {
  let state: Task = stopped;
  const calls = service({
    [TASKS_API]: () => list([state])(),
    [`POST ${TASKS_API}/t-stop/continue`]: () => {
      state = { ...stopped, state: "running", reason: undefined };
      return { body: state };
    },
  });
  open();
  fireEvent.click(await screen.findByRole("button", { name: en["tasks.continue"] }));
  await waitFor(() => expect(screen.queryByRole("button", { name: en["tasks.continue"] })).toBeNull());
  expect(calls.filter((c) => c.method === "POST").map((c) => c.url)).toEqual([`${TASKS_API}/t-stop/continue`]);
  expect(screen.getByText(en["tasks.state.running"])).toBeTruthy();
});

test("Continue without the connection says so and leads to Connections", async () => {
  service({
    [TASKS_API]: list([stopped]),
    [`POST ${TASKS_API}/t-stop/continue`]: () => ({ status: 409, body: { error: "not connected" } }),
  });
  open();
  fireEvent.click(await screen.findByRole("button", { name: en["tasks.continue"] }));
  const alert = await screen.findByRole("alert");
  expect(alert.textContent).toContain(en["tasks.continue.connection"]);
  expect(within(alert).getByRole("link").getAttribute("href")).toBe("/console/connections");
});

test("while a task runs the list is read again by itself, and stops when nothing runs", async () => {
  let state: Task = running;
  const calls = service({ [TASKS_API]: () => list([state])() });
  open({ every: 20 });
  await screen.findByText(en["tasks.state.running"]);
  state = { ...done, id: "t-run" };
  await screen.findByText(en["tasks.nothing"]);
  const asked = calls.length;
  await new Promise((r) => setTimeout(r, 80));
  expect(calls.length).toBe(asked);
});

test("a notebook that does not answer is said, and a console without one warns", async () => {
  service({ [TASKS_API]: () => ({ status: 502 }) });
  open();
  expect((await screen.findByRole("alert")).textContent).toBe(en["tasks.unread"]);
  document.body.innerHTML = "";
  service({ [TASKS_API]: list([], { kept: "memory" }) });
  open();
  expect((await screen.findByRole("note")).textContent).toBe(en["tasks.memory"]);
});

test("the test task shows only when the address asks for it, and starts one", async () => {
  const calls = service({ [TASKS_API]: list([]), [`POST ${TASKS_API}`]: () => ({ status: 201, body: running }) });
  open({ search: "?test" });
  fireEvent.click(await screen.findByRole("button", { name: en["tasks.test.stops"] }));
  await waitFor(() => expect(calls.some((c) => c.method === "POST")).toBe(true));
  const sent = JSON.parse(calls.find((c) => c.method === "POST")!.body!);
  expect(sent.kind).toBe("test");
  expect(sent.input.stop).toBeGreaterThan(0);
});

test("the time a task shows leaves out the time it was stopped", async () => {
  // It ran 2 minutes and 5 seconds, and waited 2 minutes for the operator.
  const waited = { ...done, id: "t-waited", started: "2026-01-01T09:00:00Z", ended: "2026-01-01T09:04:05Z", continued: 1, idle: 120 };
  service({ [`${TASKS_API}/t-waited`]: () => ({ body: waited }), [TASKS_API]: list([waited]) });
  const time = text("tasks.took.minutes", { m: 2, s: 5 });
  const one = render(
    <I18nProvider>
      <TaskScreen id="t-waited" every={60000} />
    </I18nProvider>,
  );
  expect(await screen.findByText(text("tasks.tookFor", { time }))).toBeTruthy();
  one.unmount();
  open();
  expect(await screen.findByText(time)).toBeTruthy();
});

test("the screen of a task shows its state, each step and what it made", async () => {
  const made = { ...done, id: "t-made", project: "loja", environment: "uat", name: "Initialize", continued: 2 };
  made.steps = [step("Create the box", "done", { vendor: "gcp", made: [{ name: "aleogr-loja-uat", link: "/console/resources?x=1" }], started: "2026-01-01T09:00:00Z", ended: "2026-01-01T09:00:07Z" }), step("Point the address", "done", { vendor: "cloudflare" })];
  service({ [`${TASKS_API}/t-made`]: () => ({ body: made }) });
  const names: string[] = [];
  render(
    <I18nProvider>
      <TaskScreen id="t-made" every={60000} onName={(n) => names.push(n)} />
    </I18nProvider>,
  );
  expect(await screen.findByRole("heading", { name: "Initialize · uat · loja", level: 1 })).toBeTruthy();
  const state = part(en["tasks.state"]);
  expect(state.getByText(en["tasks.state.done"])).toBeTruthy();
  expect(state.getByText(text("tasks.continued", { n: 2 }))).toBeTruthy();
  expect(state.getByText(text("tasks.tookFor", { time: text("tasks.took.seconds", { s: 40 }) }))).toBeTruthy();
  expect(state.getByRole("link", { name: text("tasks.open", { place: "uat" }) }).getAttribute("href")).toBe("/console/projects/loja/uat");
  const steps = part(en["tasks.steps"]).getAllByRole("listitem").filter((li) => li.className.includes("tasks-step"));
  expect(steps).toHaveLength(2);
  expect(within(steps[0]).getByText(en["connections.vendor.gcp"])).toBeTruthy();
  expect(within(steps[0]).getByRole("link", { name: "aleogr-loja-uat" }).getAttribute("href")).toBe("/console/resources?x=1");
  expect(within(steps[0]).getByText(text("tasks.took.seconds", { s: 7 }))).toBeTruthy();
  await waitFor(() => expect(names).toEqual(["Initialize · uat · loja"]));
});

test("the step where a task stopped says what was answered and what Continue does", async () => {
  const one = { ...stopped };
  one.steps = [step("Create the box", "done"), step("Create the service", "stopped", { detail: "refused: no permission" }), step("Point the address", "to come")];
  let state: Task = one;
  const calls = service({
    [`${TASKS_API}/t-stop`]: () => ({ body: state }),
    [`POST ${TASKS_API}/t-stop/continue`]: () => {
      state = { ...running, id: "t-stop", continued: 1 };
      return { body: state };
    },
  });
  openOne("t-stop");
  const box = await screen.findByRole("alert");
  expect(box.textContent).toContain(text("tasks.stopped.said", { said: "refused: no permission" }));
  expect(box.textContent).toContain(en["tasks.stopped.next"]);
  expect(screen.getByText(one.reason!)).toBeTruthy();
  expect(screen.getByText(text("tasks.stoppedAfter", { time: text("tasks.took.minutes", { m: 1, s: 30 }) }))).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: en["tasks.continue"] }));
  await screen.findByText(en["tasks.state.running"]);
  expect(calls.filter((c) => c.method === "POST")).toHaveLength(1);
  expect(screen.queryByRole("alert")).toBeNull();
});

test("the sign in the top bar goes away when the task ends under the task screen", async () => {
  const session = () => ({ body: { signedIn: true, doorkeeper: "google" } });
  let now: Task = running;
  service({
    [SESSION_PATH]: session,
    [TASKS_API]: () => list([now])(),
    [`${TASKS_API}/t-run`]: () => ({ body: now }),
    "/api/connections": () => ({ body: { connections: [] } }),
  });
  render(
    <I18nProvider>
      <ThemeProvider>
        <Console path="/console/tasks/t-run" leave={() => {}} />
      </ThemeProvider>
    </I18nProvider>,
  );
  await screen.findByRole("link", { name: en["frame.tasks.running.one"] });
  now = { ...task("t-run", "done"), continued: 1 };
  fireEvent.click(screen.getByRole("button", { name: en["frame.again"] }));
  await screen.findByText(en["tasks.state.done"]);
  await waitFor(() => expect(screen.queryByRole("link", { name: en["frame.tasks.running.one"] })).toBeNull());
  expect(screen.getByText(en["tasks.continued.one"])).toBeTruthy();
});

test("a task that is not in the notebook is said", async () => {
  service({});
  openOne("gone");
  expect((await screen.findByRole("alert")).textContent).toBe(en["tasks.missing"]);
});

test("the frame shows the sign of the tasks on every screen, and the path of a task leads back to Tasks", async () => {
  const session = () => ({ body: { signedIn: true, doorkeeper: "google" } });
  service({ [SESSION_PATH]: session, [TASKS_API]: list([running, stopped]), [`${TASKS_API}/t-run`]: () => ({ body: running }), "/api/connections": () => ({ body: { connections: [] } }) });
  render(
    <I18nProvider>
      <ThemeProvider>
        <Console path="/console/tasks/t-run" leave={() => {}} />
      </ThemeProvider>
    </I18nProvider>,
  );
  expect((await screen.findByRole("link", { name: en["frame.tasks.needYou.one"] })).getAttribute("href")).toBe(TASKS_PATH);
  expect(screen.getByRole("link", { name: en["frame.tasks.running.one"] }).getAttribute("href")).toBe(TASKS_PATH);
  const path = within(screen.getByRole("navigation", { name: en["frame.path"] }));
  await waitFor(() => expect(path.getByRole("listitem", { current: "page" }).textContent).toBe("Initialize · uat · loja"));
  expect(path.getByRole("link", { name: en["place.tasks"] }).getAttribute("href")).toBe(TASKS_PATH);
});

test("the task screen shows the cost approved and what was shown before it started", async () => {
  const made = task("t-new", "done", {
    name: "New project",
    environment: undefined,
    before: [{ what: "Create the repository, private and with nothing in it", where: "GitHub · operator/padaria" }],
    giveBack: ["github write"],
  });
  service({ [`${TASKS_API}/t-new`]: () => ({ body: made }) });
  openOne("t-new");
  expect(await screen.findByText(text("tasks.cost", { cost: en["tasks.cost.none"] }))).toBeTruthy();
  expect(screen.getByText(en["tasks.before"])).toBeTruthy();
  expect(screen.getByText("Create the repository, private and with nothing in it")).toBeTruthy();
  expect(screen.getByText(text("tasks.before.raised", { vendors: en["connections.vendor.github"] }))).toBeTruthy();
});

test("a task whose kind gave a total shows it as the cost approved and under what was shown", async () => {
  const made = task("t-plat", "done", {
    name: "Create the shared platform",
    environment: undefined,
    before: [
      { what: "Create the instance", where: "Google Cloud · us-central1", cost: "US$7.67 a month while it is on" },
      { what: "Create the disk", where: "Google Cloud · us-central1", cost: "US$1.70 a month" },
    ],
    cost: "US$1.70 a month stopped, US$9.37 always on",
    costNote: "Prices of the vendor's list.",
  });
  service({ [`${TASKS_API}/t-plat`]: () => ({ body: made }) });
  openOne("t-plat");
  expect(await screen.findByText(text("tasks.cost", { cost: "US$1.70 a month stopped, US$9.37 always on" }))).toBeTruthy();
  const foot = document.querySelector(".tasks-before tfoot");
  expect(foot?.textContent).toContain("US$1.70 a month stopped, US$9.37 always on");
  expect(foot?.textContent).toContain("Prices of the vendor's list.");
});

test("a task that said a cost for each month keeps it: expected and at worst", async () => {
  const made = task("t-open", "done", {
    name: "Open to everyone",
    environment: "prd",
    before: [{ what: "Who opens loja.com.br", where: "Cloudflare", now: "2 guests", after: "Anyone" }],
    monthly: [
      { what: "Service web", where: "", cost: "US$0.00, within the free amounts", worst: "About US$65, busy day and night all month" },
      { what: "Total", where: "", cost: "US$0.00", worst: "About US$65, plus US$0.19 for each GiB sent" },
    ],
    costNote: "Prices of the vendor's list",
  });
  service({ [`${TASKS_API}/t-open`]: () => ({ body: made }) });
  openOne("t-open");
  expect(await screen.findByText(text("tasks.cost", { cost: text("tasks.cost.monthly", { expected: "US$0.00", worst: "About US$65, plus US$0.19 for each GiB sent" }) }))).toBeTruthy();
  const shown = within(document.querySelector(".tasks-before") as HTMLElement);
  expect(shown.getByRole("region", { name: en["launch.cost"], hidden: true }).textContent).toContain("busy day and night");
});

test("continuing without the access to write offers to raise it for the task, and continues on the way back", async () => {
  let raised = false;
  const answers = {
    [`${TASKS_API}/t-stop`]: () => ({ body: stopped }),
    [`POST ${TASKS_API}/t-stop/continue`]: () => (raised ? { body: running } : { status: 409, body: { error: "needs write" } }),
  };
  const calls: Call[] = [];
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    calls.push({ url, method: init?.method ?? "GET" });
    const key = (init?.method ?? "GET") === "GET" ? url : `${init?.method} ${url}`;
    const { status = 200, body = {} } = (answers[key as keyof typeof answers] ?? (() => ({ status: 404 })))() as { status?: number; body?: unknown };
    return Promise.resolve({ ok: status < 300, status, json: () => Promise.resolve(body), headers: { get: (name: string) => (name === "X-Connection" ? "github" : null) } });
  });
  const { unmount } = openOne("t-stop");
  fireEvent.click(await screen.findByRole("button", { name: en["tasks.continue"] }));
  const link = await screen.findByRole("link", { name: en["tasks.continue.raise"] });
  expect(link.getAttribute("href")).toBe(`/api/connections/github/raise?for=task&back=${encodeURIComponent("/console/tasks/t-stop?continue=1")}`);
  unmount();

  raised = true;
  const before = calls.filter((c) => c.method === "POST").length;
  render(
    <I18nProvider>
      <TaskScreen id="t-stop" search="?continue=1&github=raised" every={60000} />
    </I18nProvider>,
  );
  await waitFor(() => expect(calls.filter((c) => c.method === "POST").length).toBe(before + 1));
});

test("a stopped task that forgot its guest asks for it again, and sends it with Continue", async () => {
  let state: Task = { ...stopped, asksGuest: true };
  const calls = service({
    [`${TASKS_API}/t-stop`]: () => ({ body: state }),
    [`POST ${TASKS_API}/t-stop/continue`]: () => {
      state = { ...running, id: "t-stop" };
      return { body: state };
    },
  });
  openOne("t-stop");
  const field = await screen.findByLabelText(en["initialize.guest"]);
  expect(screen.getByText(en["tasks.guest.about"])).toBeTruthy();
  const button = screen.getByRole("button", { name: en["tasks.continue"] }) as HTMLButtonElement;
  expect(button.disabled).toBe(false);
  fireEvent.change(field, { target: { value: "ana" } });
  expect(button.disabled).toBe(true);
  expect(screen.getByText(en["initialize.guest.wrong"])).toBeTruthy();
  fireEvent.change(field, { target: { value: " ana@example.com " } });
  fireEvent.click(button);
  await screen.findByText(en["tasks.state.running"]);
  expect(calls.filter((c) => c.method === "POST").map((c) => c.body)).toEqual([JSON.stringify({ guest: "ana@example.com" })]);
  expect(screen.queryByLabelText(en["initialize.guest"])).toBeNull();
});

test("a task that asks for no guest shows no field", async () => {
  service({ [`${TASKS_API}/t-stop`]: () => ({ body: stopped }) });
  openOne("t-stop");
  await screen.findByRole("button", { name: en["tasks.continue"] });
  expect(screen.queryByLabelText(en["initialize.guest"])).toBeNull();
});

test("on the list, a task that asks for its guest is continued on its own screen", async () => {
  service({ [TASKS_API]: list([{ ...stopped, asksGuest: true }]) });
  open();
  const link = await screen.findByRole("link", { name: en["tasks.continue"] });
  expect(link.getAttribute("href")).toBe(taskPath("t-stop"));
  expect(screen.queryByRole("button", { name: en["tasks.continue"] })).toBeNull();
});

test("back from raising the access, a task that asks for its guest waits for it", async () => {
  const calls = service({ [`${TASKS_API}/t-stop`]: () => ({ body: { ...stopped, asksGuest: true } }) });
  render(
    <I18nProvider>
      <TaskScreen id="t-stop" search="?continue=1&github=raised" every={60000} />
    </I18nProvider>,
  );
  await screen.findByLabelText(en["initialize.guest"]);
  expect(calls.filter((c) => c.method === "POST")).toHaveLength(0);
});

test("a stopped task is given up after asking, and stays only in the history", async () => {
  const one = { ...stopped, steps: [step("Create the box", "done", { made: [{ name: "aleogr-uat-loja-b5e3", kind: "box" }] }), step("Create the service", "stopped"), step("Point the address", "to come")] };
  let state: Task = one;
  const calls = service({
    [`${TASKS_API}/t-stop`]: () => ({ body: state }),
    [`POST ${TASKS_API}/t-stop/giveup`]: () => {
      state = { ...one, state: "given up" };
      return { body: state };
    },
  });
  openOne("t-stop");
  fireEvent.click(await screen.findByRole("button", { name: en["tasks.giveUp"] }));
  const asked = part(en["tasks.giveUp.ask"]);
  expect(asked.getByText(text("tasks.giveUp.free", { what: "uat" }))).toBeTruthy();
  expect(asked.getByText(text("tasks.giveUp.stays", { made: "aleogr-uat-loja-b5e3" }))).toBeTruthy();
  expect(asked.getByText(en["tasks.giveUp.again"])).toBeTruthy();
  // Nothing is done by asking, and it can be left as it was.
  fireEvent.click(asked.getByRole("button", { name: en["tasks.giveUp.keep"] }));
  expect(screen.queryByRole("region", { name: en["tasks.giveUp.ask"] })).toBeNull();
  expect(calls.filter((c) => c.method === "POST")).toHaveLength(0);
  fireEvent.click(screen.getByRole("button", { name: en["tasks.giveUp"] }));
  fireEvent.click(screen.getByRole("button", { name: en["tasks.giveUp.yes"] }));
  await screen.findByText(en["tasks.state.givenup"]);
  expect(screen.queryByRole("button", { name: en["tasks.continue"] })).toBeNull();
  expect(screen.queryByRole("button", { name: en["tasks.giveUp"] })).toBeNull();
  // The box of the step no longer offers to continue.
  expect(screen.queryByText(en["tasks.stopped.next"])).toBeNull();
});

test("giving up says what may go on costing, and when the same action does not go on", async () => {
  const one = {
    ...stopped,
    kind: "shared platform",
    project: "shared",
    environment: undefined,
    before: [{ what: "Its disk", where: "us-central1", cost: "US$1.70 a month, always" }],
    cost: "US$1.70 a month stopped",
    steps: [step("Create the box", "done", { made: [{ name: "aleogr-shared-k7m2" }] }), step("Create the network", "stopped"), step("Read it back", "to come")],
  };
  service({ [`${TASKS_API}/t-stop`]: () => ({ body: one }) });
  openOne("t-stop");
  fireEvent.click(await screen.findByRole("button", { name: en["tasks.giveUp"] }));
  const asked = part(en["tasks.giveUp.ask"]);
  expect(asked.getByText(text("tasks.giveUp.cost", { cost: "US$1.70 a month stopped" }))).toBeTruthy();
  expect(asked.getByText(en["tasks.giveUp.byHand"])).toBeTruthy();
});

test("on the list, giving up is asked on the task's own screen, and what was given up is a result", async () => {
  const given = task("t-given", "given up", { project: "acme", started: "2025-12-30T09:00:00Z", ended: "2025-12-30T09:00:40Z" });
  service({ [TASKS_API]: list([stopped, done, given]) });
  open();
  await screen.findByRole("heading", { name: new RegExp(en["tasks.history"]) });
  const now = part(en["tasks.now"]);
  expect(now.getAllByRole("listitem")).toHaveLength(1);
  expect(now.getByRole("link", { name: en["tasks.giveUp"] }).getAttribute("href")).toBe("/console/tasks/t-stop?giveup=1");
  fireEvent.change(screen.getByLabelText(en["tasks.filter.result"]), { target: { value: "given up" } });
  const rows = part(en["tasks.history"]).getAllByRole("row").slice(1);
  expect(rows).toHaveLength(1);
  expect(within(rows[0]).getByText(en["tasks.result.givenup"])).toBeTruthy();
});

test("coming from the list to give up, the question is already open", async () => {
  service({ [`${TASKS_API}/t-stop`]: () => ({ body: stopped }) });
  render(
    <I18nProvider>
      <TaskScreen id="t-stop" search="?giveup=1" every={60000} />
    </I18nProvider>,
  );
  expect(await screen.findByRole("region", { name: en["tasks.giveUp.ask"] })).toBeTruthy();
});

test("Continue beside another task that runs on the same thing says to wait for it", async () => {
  service({
    [`${TASKS_API}/t-stop`]: () => ({ body: stopped }),
    [`POST ${TASKS_API}/t-stop/continue`]: () => ({ status: 409, body: { error: "held", task: { id: "t-run", name: "Promote", state: "running" } } }),
  });
  openOne("t-stop");
  fireEvent.click(await screen.findByRole("button", { name: en["tasks.continue"] }));
  expect(await screen.findByText(en["tasks.continue.held"])).toBeTruthy();
  expect(screen.queryByRole("link", { name: en["frame.warning.link"] })).toBeNull();
});

test("a removal says that nothing comes back, and shows what it said would stay", async () => {
  const one = {
    ...stopped,
    kind: "remove tenant",
    before: [{ what: "Address acme-loja-uat", where: "Cloudflare", back: "Never again" }],
    stays: [{ what: "The data of acme", where: "Google Cloud", until: "While uat exists" }],
  };
  service({ [`${TASKS_API}/t-stop`]: () => ({ body: one }) });
  openOne("t-stop");
  fireEvent.click(await screen.findByRole("button", { name: en["tasks.giveUp"] }));
  const asked = part(en["tasks.giveUp.ask"]);
  expect(asked.getByText(en["tasks.giveUp.gone"])).toBeTruthy();
  expect(asked.getByText(en["tasks.giveUp.removal"])).toBeTruthy();
  expect(screen.getByText("Never again")).toBeTruthy();
  expect(screen.getByText("While uat exists")).toBeTruthy();
});

test("giving up a task that made nothing does not speak of what is made", async () => {
  service({ [`${TASKS_API}/t-stop`]: () => ({ body: { ...stopped, steps: [step("Create the box", "stopped")] } }) });
  openOne("t-stop");
  fireEvent.click(await screen.findByRole("button", { name: en["tasks.giveUp"] }));
  const asked = part(en["tasks.giveUp.ask"]);
  expect(asked.getByText(en["tasks.giveUp.nothing"])).toBeTruthy();
  expect(asked.getByText(en["tasks.giveUp.anew"])).toBeTruthy();
});

test("once an environment is removed its task opens the project, not what is gone", async () => {
  service({ [`${TASKS_API}/t-gone`]: () => ({ body: { ...done, id: "t-gone", kind: "remove environment", project: "loja", environment: "uat", name: "Remove uat" } }) });
  openOne("t-gone");
  const link = await screen.findByRole("link", { name: text("tasks.open", { place: "loja" }) });
  expect(link.getAttribute("href")).toBe("/console/projects/loja");
});
