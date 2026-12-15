import { afterEach, expect, test, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { App } from "./App";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test("says the service is answering when health is ok", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => new Response(JSON.stringify({ status: "ok" }), { status: 200 })),
  );
  render(<App />);
  await waitFor(() => expect(screen.getByTestId("health").textContent).toBe("answering"));
  expect(fetch).toHaveBeenCalledWith("/api/health");
});

test("says the service is silent when it fails", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => new Response("", { status: 503 })),
  );
  render(<App />);
  await waitFor(() => expect(screen.getByTestId("health").textContent).toBe("silent"));
});

test("says the service is silent when it cannot be reached", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => {
      throw new Error("network");
    }),
  );
  render(<App />);
  await waitFor(() => expect(screen.getByTestId("health").textContent).toBe("silent"));
});
