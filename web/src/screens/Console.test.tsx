import { afterEach, expect, test, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { ThemeProvider } from "../theme/ThemeProvider";
import { CONNECTIONS_API, CONNECTIONS_PATH } from "./Connections";
import { Console, PREFERENCES_PATH, SESSION_PATH, SIGN_OUT_PATH, endedPath } from "./Console";

afterEach(() => vi.unstubAllGlobals());

function service(session: () => Promise<{ ok: boolean }>) {
  const calls: { url: string; method: string }[] = [];
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    calls.push({ url, method: init?.method ?? "GET" });
    return url === SESSION_PATH ? session() : Promise.resolve({ ok: true });
  });
  return calls;
}

function open(path = "/console/projects/loja") {
  const left: string[] = [];
  render(
    <I18nProvider>
      <ThemeProvider>
        <Console path={path} leave={(to) => left.push(to)} />
      </ThemeProvider>
    </I18nProvider>,
  );
  return left;
}

test("with a session the console opens", async () => {
  service(() => Promise.resolve({ ok: true }));
  const left = open();
  expect(await screen.findByText(en["console.arriving"])).toBeTruthy();
  expect(left).toEqual([]);
});

test("nothing of the console shows before the service confirms the session", async () => {
  let answer: (v: { ok: boolean }) => void = () => {};
  service(() => new Promise((resolve) => (answer = resolve)));
  open();
  expect(document.body.textContent).toBe("");
  answer({ ok: true });
  expect(await screen.findByText(en["console.arriving"])).toBeTruthy();
});

test("without a session it leaves for the presentation, with the way back", async () => {
  service(() => Promise.resolve({ ok: false }));
  const left = open("/console/projects/loja");
  await waitFor(() => expect(left).toEqual(["/?signin=ended&next=%2Fconsole%2Fprojects%2Floja"]));
  expect(document.body.textContent).toBe("");
});

test("when the service does not answer it leaves too", async () => {
  service(() => Promise.reject(new Error("offline")));
  const left = open("/console");
  await waitFor(() => expect(left).toEqual([endedPath("/console")]));
});

test("the door leads to Preferences, and the name leads back to the console", async () => {
  service(() => Promise.resolve({ ok: true }));
  open("/console");
  const link = await screen.findByRole("link", { name: en["preferences.title"] });
  expect(link.getAttribute("href")).toBe(PREFERENCES_PATH);
  expect(screen.getByRole("link", { name: /aleogr/ }).getAttribute("href")).toBe("/console");
});

test("Preferences shows nothing before the session is confirmed", async () => {
  service(() => Promise.resolve({ ok: false }));
  const left = open(PREFERENCES_PATH);
  await waitFor(() => expect(left).toEqual([endedPath(PREFERENCES_PATH)]));
  expect(screen.queryByRole("heading", { name: en["preferences.title"] })).toBeNull();
});

test("Sign out on Preferences ends the session at the service and leaves for the root", async () => {
  const calls = service(() => Promise.resolve({ ok: true }));
  const left = open(PREFERENCES_PATH);
  expect(await screen.findByRole("heading", { name: en["preferences.title"] })).toBeTruthy();
  screen.getByRole("button", { name: en["signout"] }).click();
  await waitFor(() => expect(left).toEqual(["/"]));
  expect(calls).toContainEqual({ url: SIGN_OUT_PATH, method: "POST" });
});

test("the door leads to Connections, which opens with who is signed in", async () => {
  const calls: string[] = [];
  vi.stubGlobal("fetch", (url: string) => {
    calls.push(url);
    const body =
      url === SESSION_PATH
        ? { signedIn: true, doorkeeper: "google", since: "2026-01-01T09:00:00Z" }
        : { connections: [{ family: "cloud", vendor: "gcp", status: "not connected" }] };
    return Promise.resolve({ ok: true, json: () => Promise.resolve(body) });
  });
  const first = render(
    <I18nProvider>
      <ThemeProvider>
        <Console path="/console" leave={() => {}} />
      </ThemeProvider>
    </I18nProvider>,
  );
  const link = await screen.findByRole("link", { name: en["connections.title"] });
  expect(link.getAttribute("href")).toBe(CONNECTIONS_PATH);
  first.unmount();

  open(CONNECTIONS_PATH);
  expect(await screen.findByRole("heading", { name: en["connections.title"] })).toBeTruthy();
  expect(await screen.findByText(en["connections.signedIn.google"])).toBeTruthy();
  expect(calls).toContain(CONNECTIONS_API);
});

test("Connections shows nothing and asks nothing before the session is confirmed", async () => {
  const calls = service(() => Promise.resolve({ ok: false }));
  const left = open(CONNECTIONS_PATH);
  await waitFor(() => expect(left).toEqual([endedPath(CONNECTIONS_PATH)]));
  expect(screen.queryByRole("heading", { name: en["connections.title"] })).toBeNull();
  expect(calls.map((c) => c.url)).toEqual([SESSION_PATH]);
});
