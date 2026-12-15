import { expect, test } from "vitest";
import { render, screen } from "@testing-library/react";
import en from "./en.json";
import { I18nProvider, LANGUAGES, LANGUAGE_KEY, translate, useI18n } from "./I18nProvider";

function Probe() {
  const { language, t } = useI18n();
  return (
    <div>
      <span data-testid="language">{language}</span>
      <span data-testid="text">{t("theme.system")}</span>
    </div>
  );
}
const open = () =>
  render(
    <I18nProvider>
      <Probe />
    </I18nProvider>,
  );

test("the default language is English", () => {
  open();
  expect(screen.getByTestId("language").textContent).toBe("en");
  expect(screen.getByTestId("text").textContent).toBe(en["theme.system"]);
  expect(document.documentElement.lang).toBe("en");
});

test("a language it does not have falls back to English", () => {
  window.localStorage.setItem(LANGUAGE_KEY, "xx");
  open();
  expect(screen.getByTestId("language").textContent).toBe("en");
});

test("values fill the marked places of a text", () => {
  const texts = { ...en, "app.name": "{done} of {total} connected" };
  expect(translate(texts, "app.name", { done: 2, total: 3 })).toBe("2 of 3 connected");
  expect(translate(texts, "app.name", { done: 2 })).toBe("2 of {total} connected");
});

test("every language has exactly the keys of English, none empty", () => {
  const keys = Object.keys(en).sort();
  for (const [name, texts] of Object.entries(LANGUAGES)) {
    expect(Object.keys(texts).sort(), name).toEqual(keys);
    for (const [key, value] of Object.entries(texts)) {
      expect(value.trim(), `${name}: ${key}`).not.toBe("");
    }
  }
});
