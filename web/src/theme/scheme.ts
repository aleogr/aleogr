import {
  Hct,
  MaterialDynamicColors,
  SchemeTonalSpot,
  TonalPalette,
  argbFromHex,
  hexFromArgb,
} from "@material/material-color-utilities";

// The one color every other color comes from. Not decided by the operator
// yet: this is the blue-green of the sketches. Changing it changes both
// schemes.
export const SOURCE_COLOR = "#006A6A";

// The Material 3 color roles the console uses. Each becomes a CSS variable:
// surfaceContainerLow -> --md-surface-container-low.
export const ROLES = [
  "primary",
  "onPrimary",
  "primaryContainer",
  "onPrimaryContainer",
  "secondaryContainer",
  "onSecondaryContainer",
  "surface",
  "surfaceContainerLow",
  "surfaceContainer",
  "surfaceContainerHigh",
  "onSurface",
  "onSurfaceVariant",
  "outline",
  "outlineVariant",
  "error",
  "onError",
  "errorContainer",
  "onErrorContainer",
  "warningContainer",
  "onWarningContainer",
] as const;

// Material 3 has no color for a warning: something the operator should know
// that is not an error. It is a yellow of the same making as the others, a
// light tone with dark text in the light scheme and the reverse in the dark.
export const WARNING_COLOR = "#FFD600";

export type Role = (typeof ROLES)[number];
export type Scheme = Record<Role, string>;

type DynamicColor = { getArgb(scheme: SchemeTonalSpot): number };

export function cssVariable(role: Role): string {
  return "--md-" + role.replace(/[A-Z]/g, (letter) => "-" + letter.toLowerCase());
}

export function scheme(dark: boolean, source: string = SOURCE_COLOR): Scheme {
  const tonal = new SchemeTonalSpot(Hct.fromInt(argbFromHex(source)), dark, 0);
  const colors = MaterialDynamicColors as unknown as Record<Role, DynamicColor>;
  const result = {} as Scheme;
  const amber = Hct.fromInt(argbFromHex(WARNING_COLOR));
  const warning = TonalPalette.fromHueAndChroma(amber.hue, 48);
  for (const role of ROLES) {
    if (role === "warningContainer") result[role] = hexFromArgb(warning.tone(dark ? 30 : 90));
    else if (role === "onWarningContainer") result[role] = hexFromArgb(warning.tone(dark ? 90 : 10));
    else result[role] = hexFromArgb(colors[role].getArgb(tonal));
  }
  return result;
}
