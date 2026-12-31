import type { ReactNode } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { CONNECTIONS_PATH } from "./Connections";
import { KINDS } from "./Environment";
import { Guests } from "./Guests";
import {
  CLOUD_API,
  DOORS_API,
  PROJECTS_API,
  doorOf,
  environmentPath,
  list,
  projectName,
  record,
  systemOf,
  word,
  type CloudAnswer,
  type DoorsAnswer,
  type ProjectsAnswer,
} from "./Overview";
import { Sign, useRead, versionsOf, type Resource, type Stopped } from "./readings";
import { resourcePath } from "./Resource";
import { atDoor, databaseOf, saidOf } from "./said";
import { StatusOf } from "./StatusOf";
import { removeTenantPath } from "./RemoveTenant";
import { MakeAddress } from "./TenantAddress";
import "./signs.css";
import "./environment.css";
import "./automation.css";
import "./tenants.css";
import "./promote.css";

// What answers a tenant and is one and the same for all of them. An image
// registry or a secret serves the programs, not the tenant.
const SERVES = ["service", "job", "scheduled job", "static site", "database instance"];

// What the screen of a tenant was asked for: /console/projects/loja/uat/tenant/acme.
export function tenantAsked(path: string): { project: string; environment: string; tenant: string } | null {
  const found = /^\/console\/projects\/([^/]+)\/([^/]+)\/tenant\/([^/]+)$/.exec(path);
  if (!found) return null;
  try {
    return { project: decodeURIComponent(found[1]), environment: decodeURIComponent(found[2]), tenant: decodeURIComponent(found[3]) };
  } catch {
    return null;
  }
}

// How one tenant is in one environment (docs/layout.md, "Tenant").
export function Tenant({ project, environment, tenant, turn = 0 }: { project: string; environment: string; tenant: string; turn?: number }) {
  const { t } = useI18n();
  const projects = useRead<ProjectsAnswer>(PROJECTS_API, turn);
  const cloud = useRead<CloudAnswer>(CLOUD_API, turn);
  const doors = useRead<DoorsAnswer>(DOORS_API, turn);

  const found = projects.state === "read" ? (projects.answer.projects ?? []).find((p) => projectName(p) === project) : undefined;
  const content = record(found?.file.content);
  const said = list(content.environments)
    .map(record)
    .find((e) => word(e.name) === environment);
  const inFile = list(said?.tenants)
    .map(record)
    .find((x) => word(x.name) === tenant);
  const inCloud =
    cloud.state === "read" ? (cloud.answer.projects ?? []).find((p) => p.name === project)?.environments?.find((e) => e.name === environment) : undefined;
  const dedicated = (inCloud?.tenants ?? []).find((x) => x.name === tenant)?.resources ?? [];

  // What still stands of one that left the file: the removal is not over.
  const left = !inFile && doors.state === "read" ? atDoor(doors.answer, project, environment).find((x) => x.name === tenant) : undefined;
  const remove = removeTenantPath(project, environment, tenant);

  const heading = (
    <div className="promote-heading">
      <div>
        <h1>{tenant}</h1>
        <p className="environment-of">{t("tenant.of", { environment, project: word(content.displayName) || project })}</p>
      </div>
      {found?.file.valid && inFile && (
        <a className="automation-button automation-tonal" href={remove}>
          {t("remove")}
        </a>
      )}
    </div>
  );
  if (projects.state === "reading" || cloud.state === "reading" || (!inFile && doors.state === "reading")) {
    return (
      <main className="environment">
        {heading}
        <p className="environment-note">{t("overview.reading")}</p>
      </main>
    );
  }
  const unread = (state: "failed" | "read" | Stopped, who: string, text: TextKey) =>
    state !== "read" && (
      <p className="environment-note" role="alert">
        {t(text)} {t(`overview.unread.${state}` as TextKey, { vendor: t(`connections.vendor.${who}` as TextKey) })}
        {(state === "not connected" || state === "expired") && (
          <>
            {" "}
            <a href={CONNECTIONS_PATH}>{t("frame.warning.link")}</a>
          </>
        )}
      </p>
    );
  if (projects.state === "read" && cloud.state === "read" && !inFile && dedicated.length === 0 && !left) {
    return (
      <main className="environment">
        {heading}
        <p className="environment-note">{t("tenant.none")}</p>
        {doors.state !== "reading" && unread(doors.state, "cloudflare", "environment.address.unread")}
      </main>
    );
  }

  const says = said && inFile ? saidOf(t, project, environment, said) : null;
  const address = says?.tenant(tenant) ?? left?.address ?? "";
  // Only an address under the console's domain has a door it reads.
  const ours = !!left || word(record(said?.address).kind) === "aleogr";
  const read = ours && doors.state === "read" ? (doors.answer.doors ?? []) : null;
  const door = read ? doorOf(read, project, environment, address) : undefined;
  const ofEnvironment = read ? doorOf(read, project, environment, says?.base ?? "") : undefined;
  const closedInFile = word(said?.access) === "closed";
  const open = !!door && !door.closed && closedInFile;

  const canMake = !!read && !door && !!inCloud && !!ofEnvironment?.closed && closedInFile;

  const model = (value: unknown) =>
    word(value) === "shared" ? t("tenant.model.shared") : word(value) === "none" ? t("overview.database.none") : word(value) || t("overview.unknown");
  const versionSaid = (resources: Resource[]) => {
    const versions = versionsOf(resources);
    return versions.length === 0 ? t("version.none") : versions.length === 1 ? versions[0] : t("version.mixed", { count: versions.length });
  };
  const link = door ? (
    <a href={`https://${address}`} target="_blank" rel="noreferrer">
      {address}
    </a>
  ) : (
    address
  );

  const properties: [string, ReactNode][] = [];
  if (inFile) {
    properties.push([t("tenant.services"), model(inFile.services)]);
    properties.push([t("overview.column.database"), model(inFile.database)]);
    if (inCloud) properties.push([t("overview.column.version"), t("tenant.version.follows", { version: versionSaid(systemOf(inCloud)), environment })]);
    properties.push([t("overview.column.address"), link || t("overview.unknown")]);
  }

  const attention: string[] = [];
  if (projects.state === "read" && !inFile) attention.push(t(left ? "remove.tenant.left" : "tenant.notInFile", { name: tenant }));
  if (open) attention.push(t("environment.attention.open", { address }));
  for (const r of dedicated) {
    if (r.status === "needs attention") attention.push(t("environment.attention.resource", { name: r.name, said: r.said || t("status.needs attention") }));
  }

  // The file says which components are a static site, small services in the
  // cloud: the screen calls them what the file does.
  const sites = list(content.components)
    .map(record)
    .filter((c) => word(c.kind) === "static")
    .map((c) => word(c.name));
  const kindOf = (r: Resource, component: string) => (r.kind === "service" && sites.includes(component) ? "static site" : r.kind);
  const row = (r: Resource, component: string, version: boolean) => (
    <tr key={r.id}>
      <th scope="row">{inCloud ? <a href={resourcePath({ project, environment }, inCloud.box.id, r.id)}>{r.name}</a> : r.name}</th>
      <td>{t(`resource.kind.${KINDS.includes(r.kind) ? kindOf(r, component) : "other"}` as TextKey)}</td>
      <td>{component || t("environment.whole")}</td>
      <td>
        <StatusOf resource={r} />
      </td>
      {version && <td>{versionsOf([r]).join(", ")}</td>}
    </tr>
  );
  const table = (label: string, version: boolean, rows: ReactNode) => (
    <div className={`environment-scroll tenant-parts${version ? "" : " tenant-own"}`} role="group" aria-label={label} tabIndex={0}>
      <table>
        <thead>
          <tr>
            <th scope="col">{t("environment.column.resource")}</th>
            <th scope="col">{t("environment.column.kind")}</th>
            <th scope="col">{t("tenant.column.component")}</th>
            <th scope="col">{t("environment.column.status")}</th>
            {version && <th scope="col">{t("overview.column.version")}</th>}
          </tr>
        </thead>
        <tbody>{rows}</tbody>
      </table>
    </div>
  );
  const serves = (r: Resource) => SERVES.includes(r.kind);
  const database = databaseOf(cloud.state === "read" ? cloud.answer : null, project, environment, said, inCloud);
  const usesDatabase = database.uses && word(inFile?.database) === "shared";
  const shared = inCloud
    ? [
        ...(inCloud.components ?? []).flatMap((c) => (c.resources ?? []).filter(serves).map((r) => row(r, c.name, true))),
        ...(inCloud.shared ?? []).filter(serves).map((r) => row(r, "", true)),
        ...(usesDatabase
          ? [
              <tr key="database">
                <th scope="row">{database.name}</th>
                <td>{t("overview.column.database")}</td>
                <td>{t("environment.whole")}</td>
                <td>
                  <StatusOf resource={{ status: database.status }} />
                </td>
                <td />
              </tr>,
            ]
          : []),
      ]
    : [];

  return (
    <main className="environment">
      {heading}
      {unread(projects.state, "github", "environment.unread.file")}
      {unread(cloud.state, "gcp", "environment.unread.cloud")}

      {properties.length > 0 && (
        <dl className="environment-properties">
          {properties.map(([name, value]) => (
            <div key={name}>
              <dt>{name}</dt>
              <dd>{value}</dd>
            </div>
          ))}
        </dl>
      )}

      {attention.length > 0 && (
        <section aria-labelledby="tenant-attention">
          <h2 id="tenant-attention">{t("overview.attention")}</h2>
          <ul className="environment-attention">
            {attention.map((text) => (
              <li key={text}>
                <Sign kind="attention" />
                {text}
              </li>
            ))}
          </ul>
          {left && found?.file.valid && (
            <div className="environment-initialize">
              <p>{t(left.stands ? "remove.tenant.goesOn" : "remove.tenant.list")}</p>
              <a className="automation-button" href={remove}>
                {t("remove.finish")}
              </a>
            </div>
          )}
        </section>
      )}

      {cloud.state === "read" && (
        <section aria-labelledby="tenant-shared">
          <h2 id="tenant-shared">{t("tenant.shared")}</h2>
          {shared.length > 0 ? (
            <>
              <p className="environment-note">{t("tenant.shared.about", { environment })}</p>
              {table(t("tenant.shared"), true, shared)}
            </>
          ) : (
            <p className="environment-note">{t("tenant.shared.none", { environment })}</p>
          )}
        </section>
      )}

      {(address || dedicated.length > 0) && (
        <section aria-labelledby="tenant-only">
          <h2 id="tenant-only">{t("tenant.only")}</h2>
          {table(
            t("tenant.only"),
            false,
            <>
              {address && (
                <tr>
                  <th scope="row">
                    {link}
                    {canMake && <MakeAddress project={project} environment={environment} tenant={tenant} />}
                  </th>
                  <td>{t("overview.column.address")}</td>
                  <td>{t("environment.whole")}</td>
                  <td>
                    {!read ? (
                      <StatusOf resource={{ status: "unknown" }} />
                    ) : (
                      <>
                        <StatusOf resource={{ status: !door ? "absent" : open ? "needs attention" : "fine" }} />
                        <span className={`environment-small${canMake ? " tenant-wide" : ""}`}>
                          {door
                            ? t(door.closed ? "environment.address.closed" : "environment.address.open")
                            : ofEnvironment?.closed && closedInFile
                              ? t("environment.tenant.noAddress")
                              : t("tenant.address.absent", { environment })}
                        </span>
                      </>
                    )}
                  </td>
                </tr>
              )}
              {dedicated.map((r) => row(r, word(r.labels?.["aleogr-component"]), false))}
            </>,
          )}
          {ours && unread(doors.state === "reading" ? "read" : doors.state, "cloudflare", "environment.address.unread")}
        </section>
      )}

      {(door?.closed || (left && !left.stands)) && <Guests project={project} environment={environment} tenant={tenant} address={address} turn={turn} />}

      <p className="environment-note environment-again">
        <a href={environmentPath(project, environment)}>{t("tenant.back", { environment })}</a>
      </p>
    </main>
  );
}
