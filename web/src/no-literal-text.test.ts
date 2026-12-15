import { readFileSync, readdirSync } from "node:fs";
import { join, relative } from "node:path";
import { expect, test } from "vitest";

// Decision 39: no text is written directly in a screen. This reads every
// screen file and fails on words between tags or in the attributes a person
// reads or hears. It is a text search, not a parser: it catches the usual
// slips, and a reviewer still reads the screens.
const SRC = join(__dirname);
const READ_ATTRIBUTES = ["aria-label", "aria-description", "title", "alt", "placeholder", "label"];

function screenFiles(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) return screenFiles(path);
    return /\.tsx$/.test(entry.name) && !/\.test\.tsx$/.test(entry.name) ? [path] : [];
  });
}

export function literalTexts(source: string): string[] {
  const code = source.replace(/\/\*[\s\S]*?\*\/|\/\/.*$/gm, "");
  const found: string[] = [];
  // Words between the end of one tag and the start of the next.
  for (const match of code.matchAll(/(?<=[\w"'}/]\s*)>([^<>{}=;()]*\p{L}{2,}[^<>{}=;()]*)</gu)) {
    found.push(match[1].trim());
  }
  // Words in attributes that are read or heard.
  const attributes = new RegExp(`\\b(?:${READ_ATTRIBUTES.join("|")})=(["'])([^"']*\\p{L}[^"']*)\\1`, "gu");
  for (const match of code.matchAll(attributes)) found.push(match[2]);
  return found;
}

test("the search finds text written directly in a screen", () => {
  expect(literalTexts(`<p>Hello there</p>`)).toEqual(["Hello there"]);
  expect(literalTexts(`<button aria-label="Close">{icon}</button>`)).toEqual(["Close"]);
  expect(literalTexts(`<p className="x">{t("a.b")}</p>`)).toEqual([]);
  expect(literalTexts(`const ok = a > b && c < d;`)).toEqual([]);
  expect(literalTexts(`useState<Health>("asking")`)).toEqual([]);
});

test("no screen file has text written directly in it", () => {
  const files = screenFiles(SRC);
  expect(files.length).toBeGreaterThan(0);
  const slips = files.flatMap((file) =>
    literalTexts(readFileSync(file, "utf8")).map((text) => `${relative(SRC, file)}: "${text}"`),
  );
  expect(slips).toEqual([]);
});
