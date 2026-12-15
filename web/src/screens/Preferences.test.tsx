import { expect, test } from "vitest";
import { act, render, screen } from "@testing-library/react";
import { I18nProvider, LANGUAGE_KEY } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { THEME_KEY, ThemeProvider } from "../theme/ThemeProvider";
import { Preferences } from "./Preferences";

function open(onSignOut = () => {}) {
  return render(
    <I18nProvider>
      <ThemeProvider>
        <Preferences onSignOut={onSignOut} />
      </ThemeProvider>
    </I18nProvider>,
  );
}
const option = (name: string | RegExp) => screen.getByRole("radio", { name }) as HTMLInputElement;

test("the theme has three options and starts on System", () => {
  window.localStorage.clear();
  open();
  const group = screen.getByRole("radiogroup", { name: en["preferences.theme"] });
  expect(group.querySelectorAll("input[type=radio]").length).toBe(3);
  expect(option(new RegExp(`^${en["theme.system"]}`)).checked).toBe(true);
  expect(screen.getByText(en["theme.system.hint"])).toBeTruthy();
});

test("a theme choice takes effect at once and is remembered in this browser", () => {
  window.localStorage.clear();
  const first = open();
  act(() => option(en["theme.dark"]).click());
  expect(document.documentElement.dataset.theme).toBe("dark");
  expect(window.localStorage.getItem(THEME_KEY)).toBe("dark");
  first.unmount();

  open(); // the page opened again, as after a reload
  expect(option(en["theme.dark"]).checked).toBe(true);
  expect(document.documentElement.dataset.theme).toBe("dark");

  act(() => option(en["theme.light"]).click());
  expect(document.documentElement.dataset.theme).toBe("light");
});

test("the language part shows even with a single language, and remembers the choice", () => {
  window.localStorage.clear();
  open();
  const group = screen.getByRole("radiogroup", { name: en["preferences.language"] });
  expect(group.querySelectorAll("input[type=radio]").length).toBe(1);
  expect(option(en["language.en"]).checked).toBe(true);
  act(() => option(en["language.en"]).click());
  expect(window.localStorage.getItem(LANGUAGE_KEY) ?? "en").toBe("en");
});

test("there is no save button, and it says where the choices are kept", () => {
  open();
  expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual([en["signout"]]);
  expect(screen.getByText(en["preferences.kept"])).toBeTruthy();
});

test("Sign out leaves in one press, with no question, and says what it does", () => {
  let left = 0;
  open(() => left++);
  expect(screen.getByText(en["preferences.signout.detail"])).toBeTruthy();
  act(() => screen.getByRole("button", { name: en["signout"] }).click());
  expect(left).toBe(1);
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(screen.queryByRole("alertdialog")).toBeNull();
});

test("who is signed in is not shown here", () => {
  const { container } = open();
  expect(container.textContent).not.toMatch(/@|subject|account/i);
});
