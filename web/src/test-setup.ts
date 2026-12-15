import { afterEach, vi } from "vitest";
import { cleanup } from "@testing-library/react";

// jsdom has no matchMedia. Tests say whether the device is dark and can
// change it while a screen is open.
type Listener = (event: MediaQueryListEvent) => void;
let deviceDark = false;
const listeners = new Set<Listener>();

export function setDeviceDark(dark: boolean) {
  deviceDark = dark;
  for (const listener of listeners) listener({ matches: dark } as MediaQueryListEvent);
}

vi.stubGlobal("matchMedia", (query: string) => ({
  media: query,
  get matches() {
    return deviceDark;
  },
  addEventListener: (_: string, listener: Listener) => listeners.add(listener),
  removeEventListener: (_: string, listener: Listener) => listeners.delete(listener),
}));

afterEach(() => {
  cleanup();
  window.localStorage.clear();
  listeners.clear();
  deviceDark = false;
  document.documentElement.removeAttribute("style");
  delete document.documentElement.dataset.theme;
});
