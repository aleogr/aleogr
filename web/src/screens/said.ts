import type { TextKey } from "../i18n/I18nProvider";
import { DOMAIN, list, record, systemOf, word, type CloudAnswer, type CloudEnvironment, type DoorsAnswer } from "./Overview";
import type { Resource } from "./readings";

type T = (key: TextKey, values?: Record<string, string | number>) => string;

// What the project file says about one environment, in the words of the
// screens. The file may be invalid: what it does not say is "Not known".
export function saidOf(t: T, project: string, environment: string, said: Record<string, unknown>) {
  const unknown = t("overview.unknown");
  const versions = record(said.versions);
  const source = word(versions.source);
  const address = record(said.address);
  const access = word(said.access);
  const instance = word(record(said.database).instance);
  const base = word(address.kind) === "own" ? word(address.domain) : word(address.kind) === "aleogr" ? `${project}-${environment}.${DOMAIN}` : "";
  return {
    versions:
      source === "promoted"
        ? t(versions.confirm === true ? "environment.versions.promoted.confirm" : "environment.versions.promoted", { from: word(versions.from) })
        : source === "latest"
          ? t("environment.versions.latest")
          : unknown,
    region: word(said.region) || unknown,
    access: access === "open" || access === "closed" ? t(`environment.access.${access}`) : unknown,
    database: said.database === null ? t("overview.database.none") : instance === "shared" || instance === "own" ? t(`overview.database.${instance}`) : unknown,
    // The address, or nothing when the file does not tell it.
    base,
    address: base || unknown,
    // A tenant is a subdomain of an own domain, a prefix under the console's.
    tenant: (name: string) => (!base ? null : word(address.kind) === "own" ? `${name}.${base}` : `${name}-${base}`),
    alias: said.alias === true ? t("environment.alias.yes", { address: `${project}.${DOMAIN}` }) : t("environment.alias.no"),
  };
}

// The database of an environment kept in the shared instance: it lives in
// the box of the platform, under the name the console gives it
// (docs/naming.md), and what is inside the instance is read only while it
// is on.
export function databaseOf(cloud: CloudAnswer | null, project: string, environment: string, said: Record<string, unknown> | undefined, inCloud: CloudEnvironment | undefined) {
  const platform = (cloud?.projects ?? []).find((p) => p.name === "shared")?.environments?.[0];
  const instance: Resource | undefined = [...(platform?.shared ?? []), ...(platform?.components ?? []).flatMap((c) => c.resources ?? [])].find(
    (r) => r.kind === "database instance",
  );
  const end = inCloud ? inCloud.box.id.slice(inCloud.box.id.lastIndexOf("-") + 1) : "";
  const name = `${project}_${environment}_${end}`;
  const inside = Array.isArray(instance?.fields?.databases) ? list(instance?.fields?.databases).map(word) : null;
  const on = instance ? instance.fields?.on !== false && instance.status !== "stopped" : false;
  const made = inside?.includes(name) ?? false;
  const status = !instance ? "unknown" : !on ? "stopped" : inside === null ? "unknown" : made ? "fine" : "absent";
  // Out of the file, its programs are what tells that it has one.
  const uses = said ? word(record(said.database).instance) === "shared" : !!inCloud && systemOf(inCloud).some((r) => list(r.fields?.variables).includes("DATABASE_USER"));
  return { uses, name, instance, on, inside, made, status } as const;
}

// The tenants an environment has at its door, by their addresses and their
// guest lists, whatever the project file says: one that left the file goes
// on showing until its removal ends (docs/layout.md, "Removing").
export function atDoor(answer: DoorsAnswer, project: string, environment: string): { name: string; address: string; stands: boolean; listed: boolean }[] {
  const end = `-${project}-${environment}.${DOMAIN}`;
  const here = (x: { project: string; environment: string }) => x.project === project && x.environment === environment;
  const found = (answer.doors ?? [])
    .filter((d) => here(d) && d.address.toLowerCase().endsWith(end))
    .map((d) => ({ name: d.address.slice(0, -end.length).toLowerCase(), address: d.address, stands: true, listed: false }));
  for (const l of (answer.lists ?? []).filter(here)) {
    const at = found.find((x) => x.name === l.tenant);
    if (at) at.listed = true;
    else found.push({ name: l.tenant, address: l.address, stands: false, listed: true });
  }
  return found;
}
