import { type ReactNode } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { CONNECTIONS_PATH, type Connection } from "./Connections";
import { COSTS_API, amountWritten, type CostsAnswer } from "./Costs";
import {
  CLOUD_API,
  DOMAIN,
  DOORS_API,
  PROJECTS_API,
  aliasTo,
  doorOf,
  list,
  projectName,
  record,
  systemOf,
  word,
  type CloudAnswer,
  type CloudEnvironment,
  type Door,
  type DoorsAnswer,
  type ProjectsAnswer,
} from "./Overview";
import { Sign, counted, summarized, useRead, versionsOf, type Counted, type Resource, type Stopped, unreadPart } from "./readings";
import { AddTenant } from "./AddTenant";
import { Guests } from "./Guests";
import { initializePath } from "./Initialize";
import { changeEnvironmentPath } from "./ChangeEnvironment";
import { closePath } from "./OpenAddress";
import { applyPath, changesApi, differences, type ChangesAnswer } from "./ApplyChange";
import { MakeAddress, tenantPath } from "./TenantAddress";
import { Promote, promotable, promotionOf } from "./Promote";
import { resourcePath } from "./Resource";
import { removeEnvironmentPath } from "./RemoveEnvironment";
import { removeTenantPath } from "./RemoveTenant";
import { atDoor, databaseOf, saidOf } from "./said";
import { StatusOf } from "./StatusOf";
import "./signs.css";
import "./environment.css";
import "./automation.css";

const PLATFORM = "shared";
const PLATFORM_PATH = "/console/platform";
export const KINDS = ["service", "job", "scheduled job", "static site", "database instance", "storage bucket", "secret", "image registry"];

// What the screen of an environment was asked for: /console/projects/loja/uat.
export function environmentAsked(path: string): { project: string; environment: string } | null {
  const found = /^\/console\/projects\/([^/]+)\/([^/]+)$/.exec(path);
  if (!found) return null;
  try {
    return { project: decodeURIComponent(found[1]), environment: decodeURIComponent(found[2]) };
  } catch {
    return null;
  }
}

// One tenant of an environment: what the file says and what is dedicated
// to it in the cloud.
type Tenant = { name: string; inFile: boolean; address: string | null; services: string; database: string; resources: Resource[] };

export function Environment({
  project,
  environment,
  turn = 0,
  connections = null,
  search = "",
  leave,
}: {
  project: string;
  environment: string;
  turn?: number;
  connections?: Connection[] | null;
  search?: string;
  leave?: (to: string) => void;
}) {
  const { t, language } = useI18n();
  const projects = useRead<ProjectsAnswer>(PROJECTS_API, turn);
  const cloud = useRead<CloudAnswer>(CLOUD_API, turn);
  const costs = useRead<CostsAnswer>(COSTS_API, turn);
  const doors = useRead<DoorsAnswer>(DOORS_API, turn);

  const vendor = (name: string) => t(`connections.vendor.${name}` as TextKey);
  const why = (state: "reading" | "failed" | Stopped, who: string) =>
    state === "reading" ? t("overview.reading") : t(`overview.unread.${state}` as TextKey, { vendor: who });
  const moment = (value: unknown) => {
    const when = new Date(word(value));
    return word(value) && !Number.isNaN(when.getTime())
      ? new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" }).format(when)
      : "";
  };

  // What the project file says about the environment.
  const found = projects.state === "read" ? (projects.answer.projects ?? []).find((p) => projectName(p) === project) : undefined;
  const content = record(found?.file.content);
  const said = list(content.environments)
    .map(record)
    .find((e) => word(e.name) === environment);
  const displayName = word(content.displayName) || project;
  // What is in the cloud for it.
  const inCloud: CloudEnvironment | undefined =
    cloud.state === "read" && project !== PLATFORM
      ? (cloud.answer.projects ?? []).find((p) => p.name === project)?.environments?.find((e) => e.name === environment)
      : undefined;
  const compared = found?.file.valid && said && inCloud && project !== PLATFORM;
  const changes = useRead<ChangesAnswer>(compared ? changesApi(found.repository, project, environment) : "", turn);

  // Where its versions come from, when it receives them by promotion.
  const promotion = promotionOf(said);
  const source =
    cloud.state === "read" && promotion
      ? (cloud.answer.projects ?? []).find((p) => p.name === project)?.environments?.find((e) => e.name === promotion.from)
      : undefined;

  const heading = (
    <>
      <h1>{environment}</h1>
      <p className="environment-of">{t("environment.of", { project: displayName })}</p>
    </>
  );

  if (projects.state === "reading" || cloud.state === "reading") {
    return (
      <main className="environment">
        {heading}
        <p className="environment-note">{t("overview.reading")}</p>
      </main>
    );
  }
  const unread = (state: typeof projects.state, who: string) =>
    state !== "read" && (
      <p className="environment-note" role="alert">
        {t(who === "github" ? "environment.unread.file" : "environment.unread.cloud")} {why(state as Stopped, vendor(who))}
        {(state === "not connected" || state === "expired") && (
          <>
            {" "}
            <a href={CONNECTIONS_PATH}>{t("frame.warning.link")}</a>
          </>
        )}
      </p>
    );
  // Nothing is known of it: neither the file nor the cloud has it.
  if (projects.state === "read" && cloud.state === "read" && !said && !inCloud) {
    return (
      <main className="environment">
        {heading}
        <p className="environment-note">{t("environment.none")}</p>
      </main>
    );
  }

  const says = said ? saidOf(t, project, environment, said) : null;
  const cost = costs.state === "read" && costs.answer.able ? costs.answer : null;
  const spent = cost?.projects?.find((p) => p.name === project)?.environments.find((e) => e.name === environment)?.costs;
  const zero = (cost?.total ?? []).map((m) => ({ ...m, net: 0 }));
  const amounts = spent && spent.length > 0 ? spent : zero;

  // The address, under the console's domain or the project's own, is made by
  // the console: its door is read at the vendor.
  // Out of the file, what its door answers at goes on showing until the
  // removal ends.
  const usual = `${project}-${environment}.${DOMAIN}`;
  const onOwn = word(record(said?.address).kind) === "own";
  const standing =
    doors.state !== "read"
      ? undefined
      : (doorOf(doors.answer.doors ?? [], project, environment, usual) ??
        (doors.answer.doors ?? []).find((d) => d.own && d.project === project && d.environment === environment));
  const ours = says ? says.base : (standing?.address ?? "");
  const door = ours && doors.state === "read" ? doorOf(doors.answer.doors ?? [], project, environment, ours) : undefined;
  // The clean alias is one more address of the same door (decision 78).
  const aliasAt = `${project}.${DOMAIN}`;
  const aliasDoor = doors.state === "read" ? doorOf(doors.answer.doors ?? [], project, environment, aliasAt) : undefined;
  // Once the project is open on its own domain the alias sends the visitor
  // there, and is of no environment.
  const away = doors.state === "read" ? aliasTo(doors.answer.doors ?? [], project) : "";
  const aliasHere = !!aliasDoor || (!away && !!ours && !onOwn && said?.alias === true);
  // Open is what the file wants: until the launch ends nobody outside enters.
  const launching =
    word(said?.access) === "open" && doors.state === "read" && doorOf(doors.answer.doors ?? [], project, environment, word(record(said?.address).domain))?.closed !== false;
  const closedInFile = !said || word(said.access) === "closed";

  // One version when every program runs the same; otherwise "Mixed".
  const versionSaid = (versions: string[]) =>
    versions.length === 0 ? t("version.none") : versions.length === 1 ? versions[0] : t("version.mixed", { count: versions.length });

  // Part 1: the properties, as name and value pairs.
  const properties: [string, ReactNode][] = [];
  if (says) {
    properties.push([t("environment.versions"), says.versions]);
    properties.push([t("environment.region"), says.region]);
    properties.push([t("environment.access"), launching ? t("environment.access.launching") : says.access]);
    properties.push([t("overview.column.database"), says.database]);
    properties.push([
      t("overview.column.address"),
      door ? (
        <a href={`https://${door.address}`} target="_blank" rel="noreferrer">
          {door.address}
        </a>
      ) : (
        says.address
      ),
    ]);
    properties.push([
      t("environment.alias"),
      aliasDoor ? (
        <>
          <a href={`https://${aliasAt}`} target="_blank" rel="noreferrer">
            {aliasAt}
          </a>
          {away && <span className="environment-small">{t("environment.alias.away", { domain: away })}</span>}
        </>
      ) : away ? (
        t("environment.alias.away", { domain: away })
      ) : aliasHere && doors.state === "read" ? (
        t("environment.alias.absent", { address: aliasAt })
      ) : (
        says.alias
      ),
    ]);
  }
  if (cost) {
    properties.push([
      t("overview.column.cost"),
      amounts.length > 0 ? amounts.map((m) => amountWritten(language, m.net, m.currency)).join(" + ") : t("costs.nothing"),
    ]);
  }
  if (inCloud) {
    properties.push([t("overview.column.version"), versionSaid(versionsOf(systemOf(inCloud)))]);
    properties.push([
      t("environment.box"),
      inCloud.box.link ? (
        <a href={inCloud.box.link} target="_blank" rel="noreferrer">
          {inCloud.box.id}
        </a>
      ) : (
        inCloud.box.id
      ),
    ]);
  }

  const system = inCloud ? systemOf(inCloud) : [];
  const dedicated = inCloud?.tenants ?? [];

  // Part 2: only what asks for action, in this environment.
  const attention: { key: string; text: string; finish?: string }[] = [];
  if (found && !found.file.valid) attention.push({ key: "file", text: t("overview.attention.invalid", { project: displayName }) });
  if (cloud.state === "read" && !inCloud) attention.push({ key: "absent", text: t("environment.attention.absent") });
  if (projects.state === "read" && inCloud && !said) attention.push({ key: "extra", text: t("environment.attention.notInFile") });
  for (const r of [...system, ...dedicated.flatMap((d) => d.resources ?? [])]) {
    if (r.status === "needs attention") {
      attention.push({ key: `resource ${r.id}`, text: t("environment.attention.resource", { name: r.name, said: r.said || t("status.needs attention") }) });
    }
  }
  // What the file says and the cloud does not have that way: the service
  // compares them.
  const differ = changes.state === "read" ? (changes.answer.has?.changes ?? []) : [];
  if (differ.length > 0) attention.push({ key: "differs", text: t("apply.differs", { what: differences(t, differ).join(", ") }) });
  if (changes.state === "failed" && changes.said) attention.push({ key: "not compared", text: t("apply.unread", { why: changes.said }) });
  if (door && !door.closed && closedInFile) attention.push({ key: "open", text: t("environment.attention.open", { address: door.address }) });
  // A part that could not be read asks to be looked at. A service that is
  // not switched on in the box, a region that does not answer, or a part the
  // console never asks to read, does not.
  const quiet = (inCloud?.notRead ?? []).filter((n) => ["turned off", "some regions", "not asked"].includes(n.kind));
  for (const n of inCloud?.notRead ?? []) {
    if (!quiet.includes(n)) attention.push({ key: `unread ${n.what}`, text: unreadPart(t, n) });
  }

  const status = (r: Resource) => <StatusOf resource={r} />;
  const summary = (c: Counted) => {
    const s = summarized(c);
    return (
      <>
        {s.sign && <Sign kind={s.sign} />}
        {t(`status.summary.${s.key}`, { ...c })}
        {s.unknown > 0 && <span className="environment-small">{t("status.summary.alsoUnknown", { unknown: s.unknown })}</span>}
      </>
    );
  };
  // What a resource says beyond its status, in a few words.
  const details = (r: Resource) => {
    const f = r.fields ?? {};
    const lines: string[] = [];
    const images = word(f.version);
    if (images) lines.push(t("environment.detail.version", { version: versionsOf([r]).join(", ") || t("version.none"), image: images }));
    if (r.region) lines.push(t("environment.detail.region", { value: r.region }));
    const addresses = list(f.addresses).map(word).filter(Boolean);
    if (addresses.length > 0) lines.push(t("environment.detail.address", { value: addresses[0] }));
    if (word(f.when)) lines.push(t("environment.detail.schedule", { value: [word(f.when), word(f.timeZone)].filter(Boolean).join(" ") }));
    if (moment(f.lastRun)) lines.push(t("environment.detail.lastRun", { value: moment(f.lastRun) }));
    if (word(f.lastResult)) lines.push(t("environment.detail.lastResult", { value: word(f.lastResult) }));
    if (typeof f.on === "boolean") lines.push(t(f.on ? "environment.detail.on" : "environment.detail.off"));
    return lines.map((line) => (
      <span key={line} className="environment-line">
        {line}
      </span>
    ));
  };
  // An address of the whole environment, as one more row: its door at the
  // vendor, and whether a guest list stands in front of it.
  const cloudflare = vendor("cloudflare");
  const atTheDoor = (address: string, door: Door | undefined, kind: TextKey, absent: TextKey) => (
    <tr key={address}>
      <th scope="row">
        {door ? (
          <a href={`https://${address}`} target="_blank" rel="noreferrer">
            {address}
          </a>
        ) : (
          address
        )}
      </th>
      <td>
        {t(kind)}
        <span className="environment-small">{t("environment.address.vendorKind")}</span>
      </td>
      <td>
        {doors.state !== "read" ? (
          t("status.unknown")
        ) : door ? (
          <>
            <Sign kind={door.closed || !closedInFile ? "fine" : "attention"} />
            {t(door.closed || !closedInFile ? "status.fine" : "status.needs attention")}
          </>
        ) : (
          <>
            <Sign kind="absent" />
            {t("status.absent")}
          </>
        )}
      </td>
      <td>
        {(doors.state !== "read"
          ? [`${t("environment.address.unread")} ${why(doors.state, cloudflare)}`]
          : door
            ? [t("environment.address.door", { name: door.name }), door.to ? t("environment.alias.away", { domain: door.to }) : t(door.closed ? "environment.address.closed" : "environment.address.open")]
            : [t(absent)]
        ).map((line) => (
          <span key={line} className="environment-line">
            {line}
          </span>
        ))}
      </td>
    </tr>
  );
  const addressRow = !ours || !inCloud ? null : atTheDoor(ours, door, "overview.column.address", onOwn ? "environment.address.absent.own" : "environment.address.absent");
  const aliasRow = !aliasHere || !inCloud ? null : atTheDoor(aliasAt, aliasDoor, "environment.alias", "environment.alias.make");
  // The database of the environment, as one more row. It lives in the
  // shared instance, in the box of the platform: its name is the one the
  // console gives it (docs/naming.md), and what is inside the instance is
  // read only while it is on.
  const { uses: usesShared, name: databaseName, instance, on: instanceOn, inside, made } = databaseOf(cloud.state === "read" ? cloud.answer : null, project, environment, said, inCloud);
  // Who signs in: the accounts of this box among the users of the instance.
  const signsIn = list(instance?.fields?.databaseUsers)
    .map(word)
    .filter((u) => inCloud && u.endsWith(`@${inCloud.box.id}.iam`))
    .map((u) => u.slice(0, u.indexOf("@")).replace(`${project}-`, ""));
  const databaseRow =
    !usesShared || !inCloud ? null : (
      <tr key="database">
        <th scope="row">{databaseName}</th>
        <td>
          {t("overview.column.database")}
          <span className="environment-small">{t("environment.database.vendorKind")}</span>
        </td>
        <td>
          {!instance ? (
            t("status.unknown")
          ) : !instanceOn ? (
            <span className="environment-together">
              <Sign kind="absent" />
              {t("status.stopped")}
            </span>
          ) : inside === null ? (
            t("status.unknown")
          ) : made ? (
            <>
              <Sign kind="fine" />
              {t("status.fine")}
            </>
          ) : (
            <>
              <Sign kind="absent" />
              {t("status.absent")}
            </>
          )}
        </td>
        <td>
          {instance && (
            <span className="environment-line">
              {t("environment.database.instance")} <a href={PLATFORM_PATH}>{instance.name}</a>
            </span>
          )}
          {(!instance
            ? [t("environment.database.noInstance")]
            : !instanceOn
              ? [t("environment.database.stopped")]
              : inside === null
                ? [t("environment.database.unread")]
                : !made
                  ? [t("environment.database.absent")]
                  : [signsIn.length > 0 ? t("environment.database.users", { names: signsIn.join(", ") }) : t("environment.database.noUsers")]
          ).map((line) => (
            <span key={line} className="environment-line">
              {line}
            </span>
          ))}
        </td>
      </tr>
    );
  // A static site is, in the cloud, a small service: the file says which
  // components are one, and the screen calls them what the file does.
  const sites = list(content.components)
    .map(record)
    .filter((c) => word(c.kind) === "static")
    .map((c) => word(c.name));
  const kindOf = (r: Resource, component = "") => (r.kind === "service" && sites.includes(component) ? "static site" : r.kind);
  const table = (label: string, resources: Resource[], first: ReactNode = null, component = "") => (
    <div className="environment-scroll" role="group" aria-label={label} tabIndex={0}>
      <table>
        <thead>
          <tr>
            <th scope="col">{t("environment.column.resource")}</th>
            <th scope="col">{t("environment.column.kind")}</th>
            <th scope="col">{t("environment.column.status")}</th>
            <th scope="col">{t("environment.column.details")}</th>
          </tr>
        </thead>
        <tbody>
          {first}
          {resources.map((r) => (
            <tr key={r.id}>
              <th scope="row">
                {inCloud ? <a href={resourcePath({ project, environment }, inCloud.box.id, r.id)}>{r.name}</a> : r.name}
              </th>
              <td>
                {KINDS.includes(r.kind) ? t(`resource.kind.${kindOf(r, component)}` as TextKey) : t("resource.kind.other")}
                {r.vendorKind && <span className="environment-small">{r.vendorKind}</span>}
              </td>
              <td>{status(r)}</td>
              <td>{details(r)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );

  // The variables and secrets of a component: names only (decision 49).
  const named = (component: string, resources: Resource[]) => {
    const rows = resources.flatMap((r) => [
      ...list(r.fields?.variables)
        .map(word)
        .filter(Boolean)
        .map((name) => ({ key: `${r.id} variable ${name}`, name, of: r.name, secret: false })),
      ...list(r.fields?.secrets)
        .map(record)
        .filter((x) => word(x.name))
        .map((x) => ({ key: `${r.id} secret ${word(x.name)}`, name: word(x.name), of: r.name, secret: true })),
    ]);
    if (rows.length === 0) return null;
    return (
      <div className="environment-scroll environment-named" role="group" aria-label={t("environment.variables.of", { name: component })} tabIndex={0}>
        <table>
          <thead>
            <tr>
              <th scope="col">{t("resource.variables")}</th>
              <th scope="col">{t("environment.column.kind")}</th>
              <th scope="col">{t("resource.column.value")}</th>
              <th scope="col">{t("environment.column.resource")}</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <tr key={row.key}>
                <th scope="row">{row.name}</th>
                <td>{t(row.secret ? "resource.kind.secret" : "resource.variable")}</td>
                <td>{t("resource.neverShown")}</td>
                <td>{row.of}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    );
  };

  // Part 5: the tenants of the file, then the ones only the cloud has.
  const tenants: Tenant[] = list(said?.tenants)
    .map(record)
    .filter((x) => word(x.name))
    .map((x) => ({
      name: word(x.name),
      inFile: true,
      address: says?.tenant(word(x.name)) ?? null,
      services: word(x.services),
      database: word(x.database),
      resources: dedicated.find((d) => d.name === word(x.name))?.resources ?? [],
    }));
  for (const d of dedicated) {
    if (!tenants.some((x) => x.name === d.name)) {
      tenants.push({ name: d.name, inFile: false, address: null, services: "", database: "", resources: d.resources ?? [] });
    }
  }

  // The ones that left the file and still have an address or a guest list:
  // their removal is not over.
  const leaving = doors.state === "read" ? atDoor(doors.answer, project, environment).filter((x) => !tenants.some((y) => y.inFile && y.name === x.name)) : [];
  for (const x of leaving) {
    const known = tenants.find((y) => y.name === x.name);
    if (known) known.address = x.address;
    else tenants.push({ name: x.name, inFile: false, address: x.address, services: "", database: "", resources: [] });
  }

  // In the shared model a tenant has nothing of its own but its address,
  // which goes through the door of the environment.
  const tenantDoor = (x: Tenant) => (ours && doors.state === "read" ? doorOf(doors.answer.doors ?? [], project, environment, x.address) : undefined);
  const noAddress = (x: Tenant) => x.inFile && !!inCloud && !!ours && doors.state === "read" && !tenantDoor(x);
  // It comes after the address of the environment, which "Initialize again"
  // makes together with the ones of the tenants.
  const canMake = (x: Tenant) => noAddress(x) && !!door?.closed && closedInFile;
  const tenantShares = (x: Tenant) => (
    <>
      <span className="tenant-wide">{t("environment.tenant.shares")}</span>
      {noAddress(x) && <span className={`environment-small${canMake(x) ? " tenant-wide" : ""}`}>{t("environment.tenant.noAddress")}</span>}
    </>
  );
  for (const x of tenants) {
    const at = tenantDoor(x);
    if (at && !at.closed && closedInFile) attention.push({ key: `open ${x.name}`, text: t("environment.attention.open", { address: at.address }) });
  }

  // The ones of an environment that leaves go with it.
  for (const x of said ? leaving : []) {
    attention.push({ key: `left ${x.name}`, text: t("remove.tenant.left", { name: x.name }), finish: found?.file.valid ? removeTenantPath(project, environment, x.name) : undefined });
  }

  // Open to anyone on the project's own domain: "Close" puts the list back.
  const open = onOwn && door?.closed === false;
  // Only with a valid file in its repository can it leave: the removal
  // starts there.
  const removable = !!found?.file.valid && project !== PLATFORM;
  const beside = removable && said && (
    <>
      <a className="automation-button automation-tonal" href={removeEnvironmentPath(project, environment)} aria-label={t("remove.title", { name: environment })}>
        {t("remove")}
      </a>
      <a className="automation-button automation-tonal" href={changeEnvironmentPath(project, environment)} aria-label={t("change.title", { name: environment })}>
        {t("change")}
      </a>
      {open && (
        <a className="automation-button automation-tonal" href={closePath(project, environment)} aria-label={t("close.title", { name: environment })}>
          {t("close")}
        </a>
      )}
    </>
  );

  return (
    <main className="environment">
      {promotion && inCloud && found ? (
        <Promote
          project={project}
          environment={environment}
          from={promotion.from}
          region={word(said?.region)}
          confirm={promotion.confirm}
          repository={{ owner: found.repository.owner, name: found.repository.name }}
          lines={promotable(project, list(content.components), inCloud, source)}
          connections={connections}
          search={search}
          leave={leave}
          heading={heading}
          beside={beside}
        />
      ) : (
        <div className="promote-heading">
          <div>{heading}</div>
          {beside && <div className="promote-buttons">{beside}</div>}
        </div>
      )}
      {unread(projects.state, "github")}
      {unread(cloud.state, "gcp")}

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
        <section aria-labelledby="environment-attention">
          <h2 id="environment-attention">{t("overview.attention")}</h2>
          <ul className="environment-attention">
            {attention.map((a) => (
              <li key={a.key}>
                <Sign kind="attention" />
                <span>
                  {a.text}
                  {a.finish && (
                    <>
                      {" "}
                      <a href={a.finish}>{t("remove.finish")}</a>
                    </>
                  )}
                </span>
              </li>
            ))}
          </ul>
          {differ.length > 0 && (
            <div className="environment-initialize environment-finish">
              <p>{t("apply.rest")}</p>
              <a className="automation-button" href={applyPath(project, environment)}>
                {t("apply")}
              </a>
            </div>
          )}
          {removable && inCloud && !said && (
            <div className="environment-initialize environment-finish">
              <p>{t("remove.environment.goesOn")}</p>
              <a className="automation-button" href={removeEnvironmentPath(project, environment)}>
                {t("remove.finish")}
              </a>
            </div>
          )}
        </section>
      )}

      {cloud.state === "read" && !inCloud && (
        <>
          <p className="environment-note">{t("environment.absent")}</p>
          {said && project !== PLATFORM && (
            <div className="environment-initialize">
              <p>
                {word(record(said.versions).source) === "promoted"
                  ? t("environment.initialize.about.promoted", { from: word(record(said.versions).from) })
                  : t("environment.initialize.about")}
              </p>
              <a className="automation-button" href={initializePath(project, environment)}>
                {t("environment.initialize")}
              </a>
            </div>
          )}
        </>
      )}

      {inCloud && (
        <>
          <section aria-labelledby="environment-system">
            <h2 id="environment-system">{t("environment.system")}</h2>
            <p className="environment-note">{summary(counted(system))}</p>
            {quiet.map((n) => (
              <p key={n.what} className="environment-note">
                {unreadPart(t, n)}
              </p>
            ))}
          </section>

          <section aria-labelledby="environment-whole">
            <h2 id="environment-whole">{t("environment.whole")}</h2>
            <p className="environment-note">{t("environment.whole.about")}</p>
            {(inCloud.shared ?? []).length > 0 || addressRow || aliasRow || databaseRow ? (
              table(
                t("environment.whole"),
                inCloud.shared ?? [],
                <>
                  {addressRow}
                  {aliasRow}
                  {databaseRow}
                </>,
              )
            ) : (
              <p className="environment-note">{t("environment.whole.none")}</p>
            )}
          </section>

          <section aria-labelledby="environment-components">
            <h2 id="environment-components">{t("environment.components")}</h2>
            {(inCloud.components ?? []).length === 0 && <p className="environment-note">{t("environment.components.none")}</p>}
            {(inCloud.components ?? []).map((c) => (
              <details key={c.name} className="environment-component" open>
                <summary>
                  <h3>{c.name}</h3>
                  <span className="environment-chips">
                    {summary(counted(c.resources ?? []))}
                    <span className="environment-version">{t("version.of", { version: versionSaid(versionsOf(c.resources ?? [])) })}</span>
                  </span>
                </summary>
                {table(t("environment.resources.of", { name: c.name }), c.resources ?? [], null, c.name)}
                {named(c.name, c.resources ?? [])}
              </details>
            ))}
          </section>
        </>
      )}

      {(said || tenants.length > 0) && (
        <section aria-labelledby="environment-tenants">
          <h2 id="environment-tenants">{t("overview.column.tenants")}</h2>
          <p className="environment-note">{t("environment.tenants.about")}</p>
          {tenants.length === 0 ? (
            <p className="environment-note">{t("environment.tenants.none")}</p>
          ) : (
            <div className="environment-scroll tenant-list" role="group" aria-label={t("overview.column.tenants")} tabIndex={0}>
              <table>
                <thead>
                  <tr>
                    <th scope="col">{t("environment.column.tenant")}</th>
                    <th scope="col">{t("overview.column.address")}</th>
                    <th scope="col">{t("environment.column.model")}</th>
                    <th scope="col">{t("environment.column.tenantStatus")}</th>
                  </tr>
                </thead>
                <tbody>
                  {tenants.map((x) => (
                    <tr key={x.name}>
                      <th scope="row">
                        <a href={tenantPath(project, environment, x.name)}>{x.name}</a>
                        {!x.inFile && <span className="environment-small">{t("overview.status.notInFile")}</span>}
                      </th>
                      <td>
                        {tenantDoor(x) ? (
                          <a href={`https://${x.address}`} target="_blank" rel="noreferrer">
                            {x.address}
                          </a>
                        ) : (
                          (x.address ?? t("overview.unknown"))
                        )}
                        {canMake(x) && <MakeAddress project={project} environment={environment} tenant={x.name} />}
                      </td>
                      <td className="tenant-wide">
                        {x.inFile ? t("environment.model", { services: x.services || t("overview.unknown"), database: x.database || t("overview.unknown") }) : t("overview.unknown")}
                      </td>
                      <td>
                        {x.resources.length > 0
                          ? summary(counted(x.resources))
                          : cloud.state !== "read"
                            ? t("overview.status.unread")
                            : inCloud
                              ? tenantShares(x)
                              : t("overview.status.absent")}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          {said && found?.file.valid && project !== PLATFORM && (
            <AddTenant
              project={project}
              environment={environment}
              repository={{ owner: found.repository.owner, name: found.repository.name }}
              closed={closedInFile}
              tenants={tenants.filter((x) => x.inFile).map((x) => x.name)}
              components={list(content.components).map((c) => word(record(c).name))}
              environments={list(content.environments).map((e) => word(record(e).name))}
              address={(name) => says?.tenant(name) ?? null}
              connections={connections}
              search={search}
              leave={leave}
            />
          )}
          {dedicated
            .filter((d) => (d.resources ?? []).length > 0)
            .map((d) => (
              <details key={d.name} className="environment-component" open>
                <summary>
                  <h3>{t("environment.tenant.only", { name: d.name })}</h3>
                  <span className="environment-chips">{summary(counted(d.resources ?? []))}</span>
                </summary>
                {table(t("environment.tenant.only", { name: d.name }), d.resources ?? [])}
              </details>
            ))}
        </section>
      )}

      {inCloud && door?.closed && <Guests project={project} environment={environment} address={door.address} turn={turn} tenants={tenants.some((x) => tenantDoor(x))} />}

      {inCloud && open && (
        <section aria-labelledby="environment-guests">
          <h2 id="environment-guests">{t("guests")}</h2>
          <p className="environment-note">{t("guests.kept", { domain: door.address, name: environment })}</p>
        </section>
      )}

      {inCloud && (inCloud.notManaged ?? []).length > 0 && (
        <section aria-labelledby="environment-outside">
          <h2 id="environment-outside">{t("environment.notManaged")}</h2>
          <p className="environment-note">{t("environment.notManaged.about")}</p>
          {table(t("environment.notManaged"), inCloud.notManaged ?? [])}
        </section>
      )}

      {inCloud && said && project !== PLATFORM && (
        <p className="environment-note environment-again">
          {t("environment.initialize.again")} <a href={initializePath(project, environment)}>{t("environment.initialize.again.link")}</a>
        </p>
      )}
    </main>
  );
}
