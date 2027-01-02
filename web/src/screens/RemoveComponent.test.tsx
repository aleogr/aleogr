import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import type { Connection } from "./Connections";
import { CLOUD_API, PROJECTS_API } from "./Overview";
import { Project } from "./Project";
import { REMOVE_COMPONENT_KEY, RemoveComponent, componentLeftApi, removeComponentAsked, removeComponentPath } from "./RemoveComponent";
import { TASKS_API, TASKS_PLAN_API } from "./starting";

beforeEach(() => window.sessionStorage.clear());
afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) => en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));
const page = "/console/projects/loja/component/help/remove";
const web = { name: "web", kind: "service", address: "main" };
const help = { name: "help", kind: "static", address: "path" };
const cleanup_ = { name: "cleanup", kind: "job" };
const projects = (components: unknown[]) => ({
  projects: [
    {
      repository: { owner: "example-org", name: "loja-repo", link: "" },
      file: { found: true, valid: true, content: { name: "loja", displayName: "Loja", components, environments: [{ name: "dev", versions: { source: "latest" }, address: { kind: "aleogr" } }] } },
    },
  ],
});
const service_ = (name: string) => ({ name, resources: [{ id: name, kind: "service", name: `loja-${name}`, status: "fine" }] });
const cloud = {
  projects: [{ name: "loja", environments: [{ name: "dev", box: { id: "aleogr-dev-loja-a1b2" }, components: [service_("help"), service_("web")], shared: [], tenants: [], notManaged: [], notRead: [] }] }],
};
const has = [{ environment: "dev", box: "aleogr-dev-loja-a1b2", region: "us-central1", path: "/help", images: true }];
const input = { owner: "example-org", name: "loja-repo", project: "loja", component: "help" };
const plan = { name: "x", before: [{ what: "dev: service loja-help", where: "Google Cloud", back: "No, never" }], cost: "No cost", steps: ["a"], needs: [{ vendor: "gcp", write: true }] };
const connections = [{ vendor: "gcp", status: "connected", access: "read" }] as Connection[];

function service({ file = [web], left = has as unknown[], status = 200, said = "", start = { status: 201, body: { id: "t1" } as unknown } } = {}) {
  const sent: { url: string; body: string }[] = [];
  const answers: Record<string, { status: number; body: unknown }> = {
    [PROJECTS_API]: { status: 200, body: projects(file) },
    [CLOUD_API]: { status: 200, body: cloud },
    [componentLeftApi("loja", "help")]: { status, body: said ? { error: "unavailable", detail: said } : { has: left } },
    [TASKS_API]: start,
  };
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    if (init?.method === "POST") sent.push({ url, body: String(init.body) });
    const a = url === TASKS_PLAN_API ? { status: 200, body: String(init?.body).includes("take component out") ? plan : { ...plan, stays: [{ what: "Its code", where: "GitHub", until: "Always" }] } } : (answers[url] ?? { status: 500, body: {} });
    return Promise.resolve(new Response(JSON.stringify(a.body), { status: a.status }));
  });
  return sent;
}
function open(search = "") {
  const leave = vi.fn();
  render(
    <I18nProvider>
      <RemoveComponent project="loja" component="help" connections={connections} search={search} leave={leave} />
    </I18nProvider>,
  );
  return leave;
}
const title = text("remove.title", { name: "help" });
const removal = JSON.stringify({ kind: "remove component", input: { ...input, has } });

test("the page is asked for under the project", () => {
  expect(removeComponentPath("loja", "help")).toBe(page);
  expect(removeComponentAsked(page)).toEqual({ project: "loja", component: "help" });
  expect(removeComponentAsked("/console/projects/loja/uat/tenant/acme/remove")).toBeNull();
});

test("in the file, the first step is the pull request, with nothing to type", async () => {
  const sent = service({ file: [web, help] });
  const leave = open();
  expect(await screen.findByText(text("remove.step", { step: 1 }))).toBeTruthy();
  expect(screen.queryByRole("textbox")).toBeNull();
  fireEvent.click(await screen.findByRole("button", { name: en["automation.start"] }));
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(sent[1]).toEqual({ url: TASKS_API, body: JSON.stringify({ kind: "take component out", input }) });
});

test("out of the file, the name is typed and what was shown is sent back", async () => {
  const sent = service();
  const leave = open();
  expect(await screen.findByText(text("remove.step", { step: 2 }))).toBeTruthy();
  expect(await screen.findByText("No, never")).toBeTruthy();
  expect(screen.getByText("Always")).toBeTruthy();
  const button = screen.getByRole("button", { name: title }) as HTMLButtonElement;
  expect(button.disabled).toBe(true);
  fireEvent.change(screen.getByLabelText(text("remove.type", { name: "help" })), { target: { value: "help" } });
  fireEvent.click(button);
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(sent).toEqual([
    { url: TASKS_PLAN_API, body: removal },
    { url: TASKS_API, body: removal },
  ]);
});

test("the access goes up first, and the same removal starts on the way back", async () => {
  service({ start: { status: 409, body: { error: "needs write" } } });
  const first = open();
  fireEvent.change(await screen.findByLabelText(text("remove.type", { name: "help" })), { target: { value: "help" } });
  fireEvent.click(screen.getByRole("button", { name: title }));
  await waitFor(() => expect(first).toHaveBeenCalledWith(`/api/connections/gcp/raise?for=task&back=${encodeURIComponent(page)}`));
  expect(window.sessionStorage.getItem(REMOVE_COMPONENT_KEY)).toBe(removal);
  cleanup();
  const sent = service();
  const leave = open("?gcp=raised");
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(sent.filter((s) => s.url === TASKS_API)).toEqual([{ url: TASKS_API, body: removal }]);
});

test("nothing starts when it is the only one, alone at the address, gone, or not read", async () => {
  const sent: unknown[][] = [];
  for (const [world, key] of [
    [{ file: [help] }, "remove.component.last"],
    [{ file: [help, cleanup_] }, "remove.component.alone"],
    [{ left: [] }, "remove.component.none"],
    [{ status: 502 }, "overview.unread.failed"],
  ] as const) {
    sent.push(service(world as object));
    open();
    expect(await screen.findByText(text(key, { name: "help", vendor: en["connections.vendor.gcp"] }))).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
    cleanup();
  }
  expect(sent.flat()).toEqual([]);
});

test("when what it has is not known, the page says why", async () => {
  service({ status: 424, said: "in dev, Cloud Run jobs could not be read" });
  open();
  expect(await screen.findByText(text("remove.component.unread", { name: "help", why: "in dev, Cloud Run jobs could not be read" }))).toBeTruthy();
  expect(screen.queryByRole("button")).toBeNull();
});

const project = () =>
  render(
    <I18nProvider>
      <Project project="loja" />
    </I18nProvider>,
  );

test("each component of the file has its link, and one that left is finished", async () => {
  service({ file: [web, help] });
  project();
  const link = await screen.findByRole("link", { name: title });
  expect(link.getAttribute("href")).toBe(page);
  expect(link.textContent).toBe(en.remove);
  expect(screen.queryByRole("link", { name: en["remove.finish"] })).toBeNull();
  cleanup();
  service();
  project();
  expect((await screen.findByRole("link", { name: en["remove.finish"] })).getAttribute("href")).toBe(page);
  expect(screen.getByText(text("remove.component.left", { name: "help" }), { exact: false })).toBeTruthy();
  expect(screen.getByText(en["remove.component.goesOn"])).toBeTruthy();
  expect(screen.queryByRole("link", { name: title })).toBeNull();
});
