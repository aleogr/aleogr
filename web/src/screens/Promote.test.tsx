import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { Environment } from "./Environment";
import { CLOUD_API, PROJECTS_API } from "./Overview";
import { TASKS_API, TASKS_PLAN_API } from "./starting";

beforeEach(() => window.sessionStorage.clear());
afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string> = {}) => en[key].replace(/\{(\w+)\}/g, (_, name: string) => values[name]);
const COMMIT = "0123456789abcdef0123456789abcdef01234567";
const DIGEST = `sha256:${"a".repeat(64)}`;
const image = (name: string, end: string) => `us-central1-docker.pkg.dev/aleogr-dev-loja-a1b2/loja/${name}${end}`;
const SAMPLE = "us-docker.pkg.dev/cloudrun/container/hello";

const file = (confirm: boolean) => ({
  version: 1,
  name: "loja",
  displayName: "Loja",
  components: [
    { name: "web", kind: "service" },
    { name: "help", kind: "static" },
    { name: "cleanup", kind: "job" },
    { name: "empty", kind: "service" },
  ],
  environments: [
    { name: "dev", region: "us-central1", versions: { source: "latest" }, tenants: [] },
    { name: "uat", region: "us-central1", versions: { source: "promoted", from: "dev", confirm }, tenants: [] },
  ],
});
const program = (name: string, kind: string, fields: Record<string, unknown>) => ({
  name,
  resources: [{ id: name, kind, name: `loja-${name}`, status: "fine", fields }],
});
const environment = (name: string, components: unknown[]) => ({ name, box: { id: `aleogr-${name}-loja-a1b2` }, components, shared: [], tenants: [], notManaged: [], notRead: [] });
const cloud = {
  projects: [
    {
      name: "loja",
      environments: [
        environment("dev", [
          program("web", "service", { version: image("web", `:${COMMIT}`) }),
          program("help", "service", { version: image("help", `:${COMMIT}`) }),
          program("cleanup", "job", { version: image("cleanup", `:${COMMIT}`) }),
          program("empty", "service", { version: SAMPLE }),
        ]),
        environment("uat", [
          program("web", "service", { version: SAMPLE }),
          // The same version: named by its digest, known by its label.
          program("help", "service", { version: image("help", `@${DIGEST}`), versionName: COMMIT }),
          program("cleanup", "job", { version: image("cleanup", `@${DIGEST}`), versionName: "f".repeat(40) }),
          program("empty", "service", { version: SAMPLE }),
        ]),
      ],
    },
  ],
};
const plan = { name: "Promote from dev", before: [{ what: "Service loja-web", where: "Google Cloud" }], steps: ["one"], needs: [], cost: "No cost" };

function open({ name = "uat", confirm = false, search = "", start = { status: 201, body: { id: "t1" } as unknown } } = {}) {
  const sent: { url: string; body: { input: Record<string, unknown> } }[] = [];
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    if (init?.body) sent.push({ url, body: JSON.parse(String(init.body)) });
    const said =
      url === PROJECTS_API
        ? { status: 200, body: { projects: [{ repository: { owner: "example-org", name: "loja" }, file: { found: true, valid: true, problems: [], content: file(confirm) } }] } }
        : url === CLOUD_API
          ? { status: 200, body: cloud }
          : url === TASKS_PLAN_API
            ? { status: 200, body: plan }
            : url === TASKS_API
              ? start
              : { status: 500, body: {} };
    return Promise.resolve({ ok: said.status < 300, status: said.status, json: () => Promise.resolve(said.body) });
  });
  const leave = vi.fn();
  render(
    <I18nProvider>
      <Environment project="loja" environment={name} search={search} leave={leave} />
    </I18nProvider>,
  );
  return { sent, leave };
}
const button = (name: string) => screen.findByRole("button", { name });
const title = text("promote.title", { from: "dev" });

test("an environment that takes the newest version by itself has no Promote", async () => {
  open({ name: "dev" });
  await screen.findByRole("heading", { name: en["environment.system"] });
  expect(screen.queryByRole("button", { name: /Promote/ })).toBeNull();
});

test("the box shows both versions, and marks what can go", async () => {
  open();
  fireEvent.click(await button(title));
  const box = within(screen.getByRole("region", { name: title }));
  const mark = (name: string) => box.getByRole("checkbox", { name }) as HTMLInputElement;
  expect([mark("web").checked, mark("cleanup").checked]).toEqual([true, true]);
  // The same version, and one with no version: they do not go.
  expect([mark("help").disabled, mark("help").checked, mark("empty").disabled]).toEqual([true, false, true]);
  const row = (name: string) => [...mark(name).closest("tr")!.querySelectorAll("td")].map((d) => d.textContent);
  expect(row("web")).toEqual(["0123456", en["version.none"]]);
  expect(row("help")).toEqual(["0123456", `0123456${en["promote.same"]}`]);
  expect(row("cleanup")).toEqual(["0123456", "fffffff"]);
  fireEvent.click(mark("web"));
  fireEvent.click(mark("cleanup"));
  expect((box.getByRole("button", { name: en["promote.next"] }) as HTMLButtonElement).disabled).toBe(true);
  fireEvent.click(box.getByRole("button", { name: en["automation.cancel"] }));
  expect(screen.queryByRole("region", { name: title })).toBeNull();
});

test("one component alone is promoted, after what will happen is shown", async () => {
  const { sent, leave } = open();
  fireEvent.click(await button(title));
  fireEvent.click(screen.getByRole("checkbox", { name: "cleanup" }));
  fireEvent.click(await button(en["promote.next"]));
  fireEvent.click(await button(en["automation.start"]));
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(sent.map((s) => s.url)).toEqual([TASKS_PLAN_API, TASKS_API]);
  expect(sent[1].body.input).toEqual({
    owner: "example-org",
    name: "loja",
    project: "loja",
    environment: "uat",
    from: "dev",
    region: "us-central1",
    components: [{ name: "web", image: image("web", `:${COMMIT}`), version: "0123456" }],
  });
});

test("an environment with its own confirmation waits for it", async () => {
  const { sent } = open({ confirm: true });
  fireEvent.click(await button(title));
  fireEvent.click(await button(en["promote.next"]));
  const go = (await button(en["automation.start"])) as HTMLButtonElement;
  expect(go.disabled).toBe(true);
  fireEvent.click(screen.getByRole("switch"));
  expect(go.disabled).toBe(false);
  fireEvent.click(go);
  await waitFor(() => expect(sent.at(-1)?.url).toBe(TASKS_API));
  expect(sent.at(-1)?.body.input.confirmed).toBe(true);
});

test("back from raising the access, what starts is what was shown", async () => {
  const first = open({ start: { status: 409, body: { error: "needs write" } } });
  fireEvent.click(await button(title));
  fireEvent.click(await button(en["promote.next"]));
  fireEvent.click(await button(en["automation.start"]));
  await waitFor(() => expect(first.leave).toHaveBeenCalledWith(expect.stringContaining("/gcp/raise?for=task&back=%2Fconsole%2Fprojects%2Floja%2Fuat")));
  const shown = first.sent.at(-1)?.body;
  document.body.innerHTML = "";
  const second = open({ search: "?gcp=raised" });
  await waitFor(() => expect(second.leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(second.sent.find((s) => s.url === TASKS_API)?.body).toEqual(shown);
});

test("when another task holds the environment the screen names it and leads to it", async () => {
  open({ start: { status: 409, body: { error: "held", task: { id: "t-1", name: "Initialize", state: "stopped", project: "loja", environment: "uat" } } } });
  fireEvent.click(await button(title));
  fireEvent.click(await button(en["promote.next"]));
  fireEvent.click(await button(en["automation.start"]));
  expect((await screen.findByRole("alert")).textContent).toContain(en["starting.failed.held.stopped"].replace("{what}", "uat · loja"));
  expect(screen.getByRole("link", { name: en["starting.failed.held.open"].replace("{name}", "Initialize") }).getAttribute("href")).toBe("/console/tasks/t-1");
});
