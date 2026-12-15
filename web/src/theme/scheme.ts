import {
  Hct,
  MaterialDynamicColors,
  SchemeTonalSpot,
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
] as const;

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
  for (const role of ROLES) result[role] = hexFromArgb(colors[role].getArgb(tonal));
  return result;
}
