import type { TextKey } from "../i18n/I18nProvider";
import { DOMAIN, record, word } from "./Overview";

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
