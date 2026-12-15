import { afterEach, expect, test, vi } from "vitest";
import { act, render, screen, waitFor } from "@testing-library/react";
import { App } from "./App";
import { I18nProvider } from "./i18n/I18nProvider";
import en from "./i18n/en.json";
import { ThemeProvider } from "./theme/ThemeProvider";

afterEach(() => vi.unstubAllGlobals());

function open(answer: () => Promise<Response>) {
  vi.stubGlobal("fetch", vi.fn(answer));
  return render(
    <I18nProvider>
      <ThemeProvider>
        <App />
      </ThemeProvider>
    </I18nProvider>,
  );
}
const health = () => screen.getByTestId("health");

test("says the service is answering when health is ok", async () => {
  open(async () => new Response(JSON.stringify({ status: "ok" }), { status: 200 }));
  await waitFor(() => expect(health().dataset.health).toBe("answering"));
  expect(health().textContent).toBe(en["health.answering"]);
  expect(fetch).toHaveBeenCalledWith("/api/health");
});

test("says the service is not answering when it fails", async () => {
  open(async () => new Response("", { status: 503 }));
  await waitFor(() => expect(health().dataset.health).toBe("silent"));
  expect(health().textContent).toBe(en["health.silent"]);
});

test("says the service is not answering when it cannot be reached", async () => {
  open(async () => {
    throw new Error("network");
  });
  await waitFor(() => expect(health().dataset.health).toBe("silent"));
});

test("the theme can be chosen on screen, by its translated name", async () => {
  open(async () => new Response(JSON.stringify({ status: "ok" }), { status: 200 }));
  await waitFor(() => expect(health().dataset.health).toBe("answering"));
  const system = screen.getByRole("radio", { name: new RegExp(en["theme.system"]) });
  const dark = screen.getByRole("radio", { name: en["theme.dark"] });
  expect((system as HTMLInputElement).checked).toBe(true);
  act(() => dark.click());
  expect((dark as HTMLInputElement).checked).toBe(true);
  expect(document.documentElement.dataset.theme).toBe("dark");
});
