import { expect, test } from "vitest";
import { ROLES, cssVariable, scheme } from "./scheme";

// Relative luminance and contrast as WCAG 2 defines them.
function luminance(hex: string): number {
  const channel = (i: number) => {
    const v = parseInt(hex.slice(i, i + 2), 16) / 255;
    return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * channel(1) + 0.7152 * channel(3) + 0.0722 * channel(5);
}
function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

test("every role has a color in both schemes", () => {
  for (const dark of [false, true]) {
    const colors = scheme(dark);
    for (const role of ROLES) expect(colors[role]).toMatch(/^#[0-9a-f]{6}$/);
  }
});

test("light and dark differ", () => {
  expect(scheme(false).surface).not.toBe(scheme(true).surface);
  expect(luminance(scheme(false).surface)).toBeGreaterThan(luminance(scheme(true).surface));
});

test("text can be read on its background in both schemes", () => {
  const pairs = [
    ["onSurface", "surface"],
    ["onSurface", "surfaceContainerLow"],
    ["onSurface", "surfaceContainerHigh"],
    ["onSurfaceVariant", "surface"],
    ["onSurfaceVariant", "surfaceContainerHigh"],
    ["onPrimary", "primary"],
    ["onPrimaryContainer", "primaryContainer"],
    ["onSecondaryContainer", "secondaryContainer"],
    ["onError", "error"],
    ["onErrorContainer", "errorContainer"],
    ["onWarningContainer", "warningContainer"],
    ["primary", "surface"],
    ["error", "surface"],
  ] as const;
  for (const dark of [false, true]) {
    const colors = scheme(dark);
    for (const [text, background] of pairs) {
      expect(
        contrast(colors[text], colors[background]),
        `${text} on ${background}, ${dark ? "dark" : "light"}`,
      ).toBeGreaterThanOrEqual(4.5);
    }
  }
});

test("another source color gives another scheme", () => {
  expect(scheme(false, "#8A2BE2").primary).not.toBe(scheme(false).primary);
});

test("a role becomes a CSS variable", () => {
  expect(cssVariable("primary")).toBe("--md-primary");
  expect(cssVariable("surfaceContainerLow")).toBe("--md-surface-container-low");
});

test("a warning is a yellow, and not the red of an error", () => {
  const hue = (hex: string) => {
    const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
    return { r, g, b };
  };
  for (const dark of [false, true]) {
    const colors = scheme(dark);
    expect(colors.warningContainer).not.toBe(colors.errorContainer);
    // Yellow: more red than blue, and green well above blue, which red lacks.
    const { r, g, b } = hue(colors.warningContainer);
    expect(r).toBeGreaterThan(b);
    expect(g).toBeGreaterThan(b);
  }
  expect(cssVariable("warningContainer")).toBe("--md-warning-container");
});
