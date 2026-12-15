import { expect, test } from "vitest";
import { act, fireEvent, render, screen } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { ThemeProvider } from "../theme/ThemeProvider";
import {
  Presentation,
  SIGN_IN_PATH,
  nextFrom,
  refusalFrom,
  signInPath,
  type Refusal,
} from "./Presentation";

function open(refusal: Refusal | null = null) {
  return render(
    <I18nProvider>
      <ThemeProvider>
        <Presentation refusal={refusal} />
      </ThemeProvider>
    </I18nProvider>,
  );
}
const opener = () => screen.getByRole("button", { name: en["signin.open"] });
const menu = () => screen.queryByRole("dialog", { name: en["signin.menu"] });

test("it opens discreet: the sentence, no menu, no data", () => {
  open();
  expect(screen.getByText(en["presentation.sentence"])).toBeTruthy();
  expect(menu()).toBeNull();
  expect(opener().getAttribute("aria-expanded")).toBe("false");
  expect(screen.queryByRole("table")).toBeNull();
  expect(screen.queryByRole("navigation")).toBeNull();
});

test("the source link leads to the repository", () => {
  open();
  const link = screen.getByRole("link", { name: en["presentation.source"] });
  expect(link.getAttribute("href")).toMatch(/^https:\/\/github\.com\//);
});

test("Sign in opens the menu with one way in, and focus goes to it", () => {
  open();
  act(() => opener().click());
  expect(opener().getAttribute("aria-expanded")).toBe("true");
  expect(menu()).not.toBeNull();
  expect(screen.getByText(en["signin.operatorOnly"])).toBeTruthy();
  const way = screen.getByRole("link", { name: en["signin.google"] });
  expect(way.getAttribute("href")).toBe(SIGN_IN_PATH);
  expect(document.activeElement).toBe(way);
  expect(screen.queryByRole("textbox")).toBeNull();
});

test("Sign in again closes the menu", () => {
  open();
  act(() => opener().click());
  act(() => opener().click());
  expect(menu()).toBeNull();
});

test("Esc closes the menu and gives focus back", () => {
  open();
  act(() => opener().click());
  fireEvent.keyDown(document, { key: "Escape" });
  expect(menu()).toBeNull();
  expect(document.activeElement).toBe(opener());
});

test("a press outside closes the menu; a press inside does not", () => {
  open();
  act(() => opener().click());
  fireEvent.pointerDown(screen.getByText(en["signin.operatorOnly"]));
  expect(menu()).not.toBeNull();
  fireEvent.pointerDown(screen.getByText(en["presentation.sentence"]));
  expect(menu()).toBeNull();
});

test.each([
  ["refused", "signin.refused.title", "signin.refused.action"],
  ["failed", "signin.failed.title", "signin.failed.action"],
  ["ended", "signin.ended.title", "signin.ended.action"],
] as const)("a sign-in that was %s opens the menu with its message", (refusal, title, action) => {
  open(refusal);
  expect(menu()).not.toBeNull();
  expect(screen.getByRole("alert").textContent).toContain(en[title]);
  expect(screen.queryByText(en["signin.operatorOnly"])).toBeNull();
  const way = screen.getByRole("link", { name: en[action] });
  expect(way.getAttribute("href")).toBe(SIGN_IN_PATH);
});

test("a refusal says nothing about who tried or who is allowed", () => {
  open("refused");
  expect(screen.getByRole("alert").textContent).not.toMatch(/@|\d{5,}/);
});

test("the reason comes from the address, and only known reasons count", () => {
  expect(refusalFrom("?signin=refused")).toBe("refused");
  expect(refusalFrom("?signin=failed")).toBe("failed");
  expect(refusalFrom("?signin=ended")).toBe("ended");
  expect(refusalFrom("?signin=anything")).toBeNull();
  expect(refusalFrom("")).toBeNull();
});

test("the theme button goes through system, light and dark, and says where it is", () => {
  open();
  const button = () => screen.getByRole("button", { name: /Change theme/ });
  expect(button().getAttribute("aria-label")).toContain(en["theme.system"]);
  act(() => button().click());
  expect(button().getAttribute("aria-label")).toContain(en["theme.light"]);
  expect(document.documentElement.dataset.theme).toBe("light");
  act(() => button().click());
  expect(button().getAttribute("aria-label")).toContain(en["theme.dark"]);
  expect(document.documentElement.dataset.theme).toBe("dark");
  act(() => button().click());
  expect(button().getAttribute("aria-label")).toContain(en["theme.system"]);
});

test("the way back to the console goes along with the sign-in", () => {
  render(
    <I18nProvider>
      <ThemeProvider>
        <Presentation refusal="ended" next="/console/projects/loja" />
      </ThemeProvider>
    </I18nProvider>,
  );
  const link = screen.getByRole("link", { name: en["signin.ended.action"] });
  expect(link.getAttribute("href")).toBe(`${SIGN_IN_PATH}?next=%2Fconsole%2Fprojects%2Floja`);
});

test("only a console page counts as a way back", () => {
  expect(nextFrom("?next=/console")).toBe("/console");
  expect(nextFrom("?signin=ended&next=%2Fconsole%2Fprojects%2Floja")).toBe("/console/projects/loja");
  expect(nextFrom("?next=https://evil.example")).toBeNull();
  expect(nextFrom("?next=/consolex")).toBeNull();
  expect(nextFrom("")).toBeNull();
  expect(signInPath(null)).toBe(SIGN_IN_PATH);
});
