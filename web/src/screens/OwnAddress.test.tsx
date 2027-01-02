import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import type { Connection } from "./Connections";
import { launchAsked } from "./Launch";
import { OWN_ADDRESS_KEY, OwnAddress, ownAddressAsked, ownAddressPath } from "./OwnAddress";
import { PROJECTS_API } from "./Overview";
import { TASKS_API, TASKS_PLAN_API } from "./starting";

beforeEach(() => window.sessionStorage.clear());
afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) => en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));
const at = "/console/launch/loja/address";
const prd = { name: "prd", region: "us-central1", versions: { source: "promoted", from: "uat" }, access: "open", address: { kind: "own", domain: "loja.com.br" }, tenants: [] };
const projects = (environments: unknown[]) => ({
  projects: [
    {
      repository: { owner: "example-org", name: "loja-repo", link: "" },
      file: {
        found: true,
        valid: true,
        content: {
          name: "loja",
          displayName: "Loja",
          components: [
            { name: "web", kind: "service", address: "main" },
            { name: "help", kind: "static", address: "path" },
            { name: "worker", kind: "service", address: "none" },
            { name: "cleanup", kind: "job" },
          ],
          environments,
        },
      },
    },
  ],
});
const plan = {
  name: "Make the address",
  before: [{ what: "Address loja.com.br: closed", where: "Cloudflare" }],
  steps: ["a"],
  needs: [{ vendor: "gcp", write: true }],
};
const connections = [{ vendor: "gcp", status: "connected", access: "read" }] as Connection[];
const wanted = JSON.stringify({
  kind: "make own address",
  input: { owner: "example-org", name: "loja-repo", project: "loja", environment: "prd", domain: "loja.com.br", door: { web: "main", help: "path" } },
});

function service(environments: unknown[], start: { status: number; body: unknown } = { status: 201, body: { id: "t1" } }) {
  const sent: { url: string; body: string }[] = [];
  const answers: Record<string, { status: number; body: unknown }> = {
    [PROJECTS_API]: { status: 200, body: projects(environments) },
    [TASKS_PLAN_API]: { status: 200, body: plan },
    [TASKS_API]: start,
  };
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    if (init?.method === "POST") sent.push({ url, body: String(init.body) });
    const a = answers[url] ?? { status: 500, body: {} };
    return Promise.resolve(new Response(JSON.stringify(a.body), { status: a.status }));
  });
  return sent;
}
function open(search = "") {
  const leave = vi.fn();
  render(
    <I18nProvider>
      <OwnAddress project="loja" connections={connections} search={search} leave={leave} />
    </I18nProvider>,
  );
  return leave;
}

test("the page is asked for under the launch, and is not the one of the parts", () => {
  expect(ownAddressPath("loja")).toBe(at);
  expect(ownAddressAsked(at)).toBe("loja");
  expect(ownAddressAsked("/console/launch/loja")).toBeNull();
  expect(launchAsked(at)).toBeNull();
});

test("the page shows what it makes and says what stays, and starts with one button", async () => {
  const sent = service([prd]);
  const leave = open();
  expect(await screen.findByText("Address loja.com.br: closed")).toBeTruthy();
  expect(screen.getByText(text("launch.address.not", { domain: "loja.com.br" }))).toBeTruthy();
  expect(screen.getByRole("heading", { level: 1, name: text("launch.address.title", { domain: "loja.com.br" }) })).toBeTruthy();
  expect(screen.getByRole("link", { name: en["automation.cancel"] }).getAttribute("href")).toBe("/console/launch/loja");
  fireEvent.click(screen.getByRole("button", { name: en["automation.start"] }));
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(sent).toEqual([
    { url: TASKS_PLAN_API, body: wanted },
    { url: TASKS_API, body: wanted },
  ]);
});

test("the access goes up first, and the same task starts on the way back", async () => {
  service([prd], { status: 409, body: { error: "needs write" } });
  const first = open();
  fireEvent.click(await screen.findByRole("button", { name: en["automation.start"] }));
  await waitFor(() => expect(first).toHaveBeenCalledWith(`/api/connections/gcp/raise?for=task&back=${encodeURIComponent(at)}`));
  expect(window.sessionStorage.getItem(OWN_ADDRESS_KEY)).toBe(wanted);
  cleanup();
  const sent = service([prd]);
  const leave = open("?gcp=raised");
  await waitFor(() => expect(leave).toHaveBeenCalledWith("/console/tasks/t1"));
  expect(sent.filter((s) => s.url === TASKS_API)).toEqual([{ url: TASKS_API, body: wanted }]);
});

test("with no launch in the file nothing starts", async () => {
  const sent = service([{ ...prd, name: "uat" }]);
  open();
  expect(await screen.findByText(en["launch.address.none"])).toBeTruthy();
  expect(screen.queryByRole("button", { name: en["automation.start"] })).toBeNull();
  expect(sent).toEqual([]);
});
