import { type TextKey } from "../i18n/I18nProvider";
import { useEffect, useState } from "react";

// Why the service would not read: the connection is missing or expired
// (409, told apart by what it says), or the account may not read (403).
export type Stopped = "not connected" | "expired" | "refused";
export type Read<T> = { state: "reading" } | { state: "failed"; said?: string } | { state: Stopped } | { state: "read"; answer: T };

export function ask<T>(url: string): Promise<Read<T>> {
  return fetch(url, { credentials: "same-origin" })
    .then((answer): Promise<Read<T>> | Read<T> => {
      if (answer.status === 403) return { state: "refused" };
      if (answer.status === 409) {
        return Promise.resolve()
          .then(() => answer.json())
          .then((said: { error?: string }): Read<T> => ({ state: said.error === "expired" ? "expired" : "not connected" }))
          .catch((): Read<T> => ({ state: "not connected" }));
      }
      // The service may say why: what was being read, and what the vendor said.
      if (!answer.ok)
        return Promise.resolve()
          .then(() => answer.json())
          .then((said: { detail?: string }): Read<T> => (said.detail ? { state: "failed", said: said.detail } : { state: "failed" }))
          .catch((): Read<T> => ({ state: "failed" }));
      return (answer.json() as Promise<T>).then((body): Read<T> => ({ state: "read", answer: body }));
    })
    .catch((): Read<T> => ({ state: "failed" }));
}

// One reading of an address of the service, read again at each turn. With no
// address nothing is asked.
export function useRead<T>(url: string, turn: number): Read<T> {
  const [read, setRead] = useState<Read<T>>({ state: "reading" });
  useEffect(() => {
    let current = true;
    setRead({ state: "reading" });
    if (!url) return;
    ask<T>(url).then((r) => current && setRead(r));
    return () => {
      current = false;
    };
  }, [url, turn]);
  return read;
}

// The three signs differ in shape, not only in color (layout, Overview):
// fine is a filled circle, needs attention a triangle, stopped or absent a
// hollow circle.
export type SignKind = "fine" | "attention" | "absent";

export function Sign({ kind }: { kind: SignKind }) {
  return (
    <svg className={`sign sign-${kind}`} viewBox="0 0 12 12" width="12" height="12" aria-hidden="true" focusable="false">
      {kind === "attention" ? <path d="M6 1 11.5 11h-11z" /> : <circle cx="6" cy="6" r={kind === "fine" ? 5 : 4.25} />}
    </svg>
  );
}

// A resource as the cloud family answers it (docs/families.md). The status
// is one of five common words; the vendor's own word is beside it.
export type Resource = {
  id: string;
  link?: string;
  kind: string;
  vendorKind?: string;
  name: string;
  region?: string;
  status: string;
  said?: string;
  labels?: Record<string, string>;
  managed?: boolean;
  fields?: Record<string, unknown>;
  readAt?: string;
  // Everything the vendor returned, with secret values already taken out.
  properties?: unknown;
};

// What the service leaves where it took a value out of what the vendor
// answered (decision 43). The screens write "Value never shown" there.
export const HIDDEN = "aleogr:value-never-shown";

// Everything inside a value as pairs of path and value, in the order it
// came: template.containers[0].image and its value.
export function flattened(value: unknown, path = ""): [string, string][] {
  if (Array.isArray(value)) {
    if (value.length === 0) return path ? [[path, "[]"]] : [];
    return value.flatMap((inner, i) => flattened(inner, `${path}[${i}]`));
  }
  if (value && typeof value === "object") {
    const pairs = Object.entries(value);
    if (pairs.length === 0) return path ? [[path, "{}"]] : [];
    return pairs.flatMap(([key, inner]) => flattened(inner, path ? `${path}.${key}` : key));
  }
  return [[path, typeof value === "string" ? value : JSON.stringify(value) ?? ""]];
}

// The sign of one status in common words. Not known has none.
export function signOf(status: string): SignKind | null {
  if (status === "fine") return "fine";
  if (status === "needs attention") return "attention";
  if (status === "stopped" || status === "absent") return "absent";
  return null;
}

// How many resources are in each status.
export type Counted = { total: number; fine: number; attention: number; stopped: number; unknown: number };

export function counted(resources: { status?: string }[]): Counted {
  const c: Counted = { total: resources.length, fine: 0, attention: 0, stopped: 0, unknown: 0 };
  for (const r of resources) {
    const sign = signOf(r.status ?? "");
    if (sign === "fine") c.fine++;
    else if (sign === "attention") c.attention++;
    else if (sign === "absent") c.stopped++;
    else c.unknown++;
  }
  return c;
}

// The summary of many statuses, as a count: one failure is enough to ask
// for attention; a stopped resource beside working ones is a normal state.
export type Summary = { sign: SignKind | null; key: "empty" | "attention" | "fine" | "stopped" | "unknown"; unknown: number };

export function summarized(c: Counted): Summary {
  if (c.total === 0) return { sign: null, key: "empty", unknown: 0 };
  if (c.attention > 0) return { sign: "attention", key: "attention", unknown: c.unknown };
  if (c.fine > 0) return { sign: "fine", key: "fine", unknown: c.unknown };
  if (c.stopped > 0) return { sign: "absent", key: "stopped", unknown: c.unknown };
  return { sign: null, key: "unknown", unknown: 0 };
}

// How the version of a program is written: the tag of its image or, when
// the image is named by its content, the start of that name. The whole
// reference stays on the screen of the environment.
export function versionWritten(image: string): string {
  const last = image.slice(image.lastIndexOf("/") + 1);
  const digest = last.indexOf("@");
  if (digest >= 0) return last.slice(digest + 1).replace(/^sha256:/, "").slice(0, 12);
  const tag = last.indexOf(":");
  const version = tag >= 0 ? last.slice(tag + 1) : "";
  // A tag that is a whole commit is cut like the vendors cut it.
  return /^[0-9a-f]{40}$/.test(version) ? version.slice(0, 7) : version;
}

// The versions running among some resources: one when every program runs
// the same, several when they are mixed, none when nothing runs a program.
export function versionsOf(resources: Resource[]): string[] {
  const all = new Set<string>();
  for (const r of resources) {
    const images = typeof r.fields?.version === "string" ? r.fields.version : "";
    // A promoted version is named by a digest; its label keeps the name it
    // had where it came from, so the two screens say the same.
    if (typeof r.fields?.versionName === "string" && images.includes("@sha256:")) {
      all.add(versionWritten(`:${r.fields.versionName}`));
      continue;
    }
    for (const image of images.split(", ")) {
      const version = versionWritten(image);
      if (version) all.add(version);
    }
  }
  return [...all].sort();
}

// A part of a box that was not read, in the words of the screen. A service
// that is not switched on in the box and a part read in all regions but some
// are not failures, and are not said as one.
export type NotRead = { what: string; kind: string; why: string };
export function unreadPart(t: (key: TextKey, values?: Record<string, string | number>) => string, n: NotRead): string {
  if (n.kind === "turned off") return t("environment.attention.turnedOff", { what: n.what });
  if (n.kind === "some regions") return t("environment.attention.someRegions", { what: n.what, regions: n.why });
  if (n.kind === "not asked") return t("environment.attention.notAsked", { what: n.what, why: n.why });
  return t("environment.attention.notRead", { what: n.what, why: n.why });
}
