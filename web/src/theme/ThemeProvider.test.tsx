import { expect, test } from "vitest";
import { act, render, screen } from "@testing-library/react";
import { setDeviceDark } from "../test-setup";
import { THEME_KEY, ThemeProvider, useTheme } from "./ThemeProvider";
import { scheme } from "./scheme";

function Probe() {
  const { theme, dark, setTheme } = useTheme();
  return (
    <div>
      <span data-testid="theme">{theme}</span>
      <span data-testid="dark">{String(dark)}</span>
      <button data-testid="to-dark" onClick={() => setTheme("dark")} />
      <button data-testid="to-light" onClick={() => setTheme("light")} />
      <button data-testid="to-system" onClick={() => setTheme("system")} />
    </div>
  );
}
const open = () =>
  render(
    <ThemeProvider>
      <Probe />
    </ThemeProvider>,
  );
const root = () => document.documentElement;
const text = (id: string) => screen.getByTestId(id).textContent;
const click = (id: string) => act(() => screen.getByTestId(id).click());

test("the default is system, and it follows a light device", () => {
  open();
  expect(text("theme")).toBe("system");
  expect(root().dataset.theme).toBe("light");
  expect(root().style.getPropertyValue("--md-surface")).toBe(scheme(false).surface);
  expect(root().style.colorScheme).toBe("light");
});

test("system follows a dark device", () => {
  setDeviceDark(true);
  open();
  expect(root().dataset.theme).toBe("dark");
  expect(root().style.getPropertyValue("--md-surface")).toBe(scheme(true).surface);
});

test("system follows the device when it changes with the screen open", () => {
  open();
  act(() => setDeviceDark(true));
  expect(root().dataset.theme).toBe("dark");
  act(() => setDeviceDark(false));
  expect(root().dataset.theme).toBe("light");
});

test("a choice takes effect at once and wins over the device", () => {
  open();
  click("to-dark");
  expect(text("theme")).toBe("dark");
  expect(root().dataset.theme).toBe("dark");
  act(() => setDeviceDark(true));
  click("to-light");
  expect(root().dataset.theme).toBe("light");
});

test("the choice is remembered in the browser", () => {
  const first = open();
  click("to-dark");
  expect(window.localStorage.getItem(THEME_KEY)).toBe("dark");
  first.unmount();
  open();
  expect(text("theme")).toBe("dark");
  expect(root().dataset.theme).toBe("dark");
});

test("going back to system is remembered too", () => {
  window.localStorage.setItem(THEME_KEY, "dark");
  open();
  click("to-system");
  expect(window.localStorage.getItem(THEME_KEY)).toBe("system");
  expect(root().dataset.theme).toBe("light");
});

test("a value it does not know falls back to system", () => {
  window.localStorage.setItem(THEME_KEY, "purple");
  open();
  expect(text("theme")).toBe("system");
});
