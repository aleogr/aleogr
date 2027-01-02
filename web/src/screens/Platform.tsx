import { useState, type ReactNode } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { CONNECTIONS_PATH } from "./Connections";
import { COSTS_API, COSTS_PATH, added, amountWritten, type CostsAnswer } from "./Costs";
import { NOT_MANAGED_PATH } from "./NotManaged";
import { CLOUD_API, PROJECTS_API, environmentPath, joined, projectPath, word, type CloudAnswer, type ProjectsAnswer } from "./Overview";
import { Sign, signOf, useRead, type Resource, type Stopped, unreadPart } from "./readings";
import { PLATFORM, PLATFORM_COPY_PATH, PLATFORM_CREATE_PATH, PLATFORM_PATH, PLATFORM_START_PATH, PLATFORM_TURN_ON_PATH, TURN_KEY, clock, copyOf, daily, shutdownOf, startOf } from "./PlatformTasks";
import { startWords } from "./PlatformStart";
import { resourcePath } from "./Resource";
import { useStart } from "./starting";
import "./signs.css";
import "./resource.css";
import "./newproject.css";
import "./automation.css";
import "./platform.css";

// Where a column of a table goes when the window is narrow.
type Fold = "first" | "second" | "under" | "whole";

export { PLATFORM_PATH };
const INSTANCE = "database instance";
const KINDS = ["service", "job", "scheduled job", "static site", "database instance", "storage bucket", "secret", "image registry", "private network"];

export function Platform({
  turn = 0,
  search = "",
  leave = (to: string) => window.location.assign(to),
}: {
  turn?: number;
  search?: string;
  leave?: (to: string) => void;
}) {
  const { t, language } = useI18n();
  // "Stop" costs nothing: it is confirmed in place and starts its task.
  const { start, busy, failed } = useStart({ storage: TURN_KEY, back: PLATFORM_PATH, vendor: "gcp", search, leave });
  const [stopping, setStopping] = useState(false);
  const cloud = useRead<CloudAnswer>(CLOUD_API, turn);
  const projects = useRead<ProjectsAnswer>(PROJECTS_API, turn);
  const costs = useRead<CostsAnswer>(COSTS_API, turn);

  if (cloud.state !== "read") {
    return (
      <main className="resource platform">
        <h1>{t("place.platform")}</h1>
        {cloud.state === "reading" ? (
          <p className="resource-note">{t("overview.reading")}</p>
        ) : (
          <p className="resource-note" role="alert">
            {t("environment.unread.cloud")} {t(`overview.unread.${cloud.state as Stopped | "failed"}` as TextKey, { vendor: t("connections.vendor.gcp") })}
            {(cloud.state === "not connected" || cloud.state === "expired") && (
              <>
                {" "}
                <a href={CONNECTIONS_PATH}>{t("frame.warning.link")}</a>
              </>
            )}
          </p>
        )}
      </main>
    );
  }
  const found = (cloud.answer.projects ?? []).find((p) => p.name === PLATFORM)?.environments?.[0];
  if (!found) {
    // Not created yet: what it is, when it comes, and what it is not.
    return (
      <main className="resource platform">
        <h1>{t("place.platform")}</h1>
        <p className="platform-state">{t("overview.platform.none")}</p>
        <p className="resource-note">{t("platform.none.holds")}</p>
        <p className="resource-note">
          {t("platform.none.notIt")} <a href={NOT_MANAGED_PATH}>{t("platform.none.see")}</a>
        </p>
        <a className="new-dashed platform-create" href={PLATFORM_CREATE_PATH}>
          <span aria-hidden="true">{t("new.plus")}</span>
          <span className="platform-create-text">
            {t("platform.create")}
            <span className="resource-small">{t("platform.create.hint")}</span>
          </span>
        </a>
      </main>
    );
  }

  const box = found.box;
  const managed = [...(found.shared ?? []), ...(found.components ?? []).flatMap((c) => c.resources ?? [])];
  const instance = managed.find((r) => r.kind === INSTANCE);
  const rest = managed.filter((r) => r !== instance);
  const outside = found.notManaged ?? [];
  // The instance is on unless the vendor says it is turned off or stopped.
  const on = instance ? instance.fields?.on !== false && instance.status !== "stopped" : false;

  // The automatic shutdown: the schedule that stops the instance.
  const shutdown = shutdownOf(rest);
  const stopsAt = shutdown ? daily(word(shutdown.fields?.when)) : null;
  const zone = word(shutdown?.fields?.timeZone);
  const address = word(instance?.fields?.address);

  // The automatic start: the schedule that turns it on, when there is one.
  const starts = startOf(rest);
  const startsWhen = starts ? startWords(t, language, word(starts.fields?.when)) : "";

  // The nightly copy: the schedule that starts it, and the newest copy of
  // each database in the backup bucket.
  const copy = copyOf(rest);
  const copiesAt = copy ? daily(word(copy.fields?.when)) : null;
  const bucket = rest.find((r) => r.kind === "storage bucket" && (r.fields?.copies !== undefined || r.fields?.copiesUnread !== undefined));
  const copies = (Array.isArray(bucket?.fields?.copies) ? bucket.fields.copies : []) as { database?: string; at?: string }[];
  const moment = (at: string) => new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" }).format(new Date(at));
  const lastCopies = !copy
    ? []
    : !bucket || word(bucket.fields?.copiesUnread)
      ? [t("platform.copy.unread")]
      : copies.length === 0
        ? [t("platform.copy.never")]
        : copies.map((c) => t("platform.copy.last", { database: word(c.database), when: c.at ? moment(c.at) : "" }));

  // The cost of the month, of the whole platform.
  const spent = costs.state === "read" && costs.answer.able ? added((costs.answer.platform ?? []).map((b) => b.costs)) : null;
  const cost =
    costs.state === "reading"
      ? t("overview.reading")
      : spent === null
        ? t("platform.cost.unread")
        : spent.length === 0
          ? t("platform.cost.none")
          : spent.map((m) => amountWritten(language, m.net, m.currency)).join(" + ");

  // Part 3: the environments whose project file chose the shared instance.
  const users =
    projects.state === "read"
      ? joined(projects.answer, cloud.answer).flatMap((b) => b.rows.filter((r) => r.database === "shared").map((r) => ({ project: b.name, row: r })))
      : null;

  const kind = (r: Resource) => (
    <>
      {KINDS.includes(r.kind) ? t(`resource.kind.${r.kind}` as TextKey) : t("resource.kind.other")}
      {r.vendorKind && <span className="resource-small">{r.vendorKind}</span>}
    </>
  );
  const status = (r: Resource) => {
    const sign = signOf(r.status);
    const known = ["fine", "needs attention", "stopped", "absent"].includes(r.status);
    return (
      <>
        {sign && <Sign kind={sign} />}
        {t(`status.${known ? r.status : "unknown"}` as TextKey)}
        {r.said && <span className="resource-small">{t("environment.said", { said: r.said })}</span>}
      </>
    );
  };
  const details = (r: Resource) => {
    const f = r.fields ?? {};
    const lines = [
      r.region && t("environment.detail.region", { value: r.region }),
      word(f.when) && t("environment.detail.schedule", { value: [word(f.when), word(f.timeZone)].filter(Boolean).join(" ") }),
      word(f.lastResult) && t("environment.detail.lastResult", { value: word(f.lastResult) }),
    ].filter(Boolean) as string[];
    return lines.map((line) => (
      <span key={line} className="resource-line">
        {line}
      </span>
    ));
  };
  // A table that folds. Each column has a kind, which says where it goes in a
  // narrow window: "first" and "second" stay side by side on the first line,
  // "under" goes to the line below them, each under one of the two, and
  // "whole" takes a line of its own. Nothing scrolls sideways. The roles are
  // written out because a row that folds is no longer laid out as a table.
  const table = (label: string, head: [Fold, string][], rows: { key: string; cells: ReactNode[] }[]) => (
    <div className="resource-scroll platform-records" role="group" aria-label={label} tabIndex={0}>
      <table role="table">
        <thead role="rowgroup">
          <tr role="row">
            {head.map(([kind, h]) => (
              <th key={h} scope="col" role="columnheader" className={`platform-${kind}`}>
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody role="rowgroup">
          {rows.map((row) => (
            <tr key={row.key} role="row">
              <th scope="row" role="rowheader" className={`platform-${head[0][0]}`}>
                {row.cells[0]}
              </th>
              {row.cells.slice(1).map((c, i) => (
                <td key={i} role="cell" className={`platform-${head[i + 1][0]}`}>
                  {c}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
  const resources = (label: string, list: Resource[], place: "platform" | null) =>
    table(
      label,
      [
        ["first", t("environment.column.resource")],
        ["whole", t("environment.column.kind")],
        ["second", t("environment.column.status")],
        ["whole", t("environment.column.details")],
      ],
      list.map((r) => ({ key: r.id, cells: [<a href={resourcePath(place, box.id, r.id)}>{r.name}</a>, kind(r), status(r), details(r)] })),
    );

  return (
    <main className="resource platform">
      <h1>{t("place.platform")}</h1>
      <dl className="resource-header">
        <div>
          <dt>{t("platform.cloud")}</dt>
          <dd>{t("connections.vendor.gcp")}</dd>
        </div>
        <div>
          <dt>{t("environment.box")}</dt>
          <dd>
            {box.name && box.name !== box.id ? `${box.name} (${box.id})` : box.id}
          </dd>
        </div>
        {box.link && (
          <div>
            <dt>{t("resource.vendor")}</dt>
            <dd>
              <a href={box.link} target="_blank" rel="noreferrer">
                {t("notManaged.box.open")}
              </a>
            </dd>
          </div>
        )}
      </dl>
      {(found.notRead ?? []).map((n) => (
        <p key={n.what} className="resource-note">
          {unreadPart(t, n)}
        </p>
      ))}

      <section aria-labelledby="platform-instance">
        <h2 id="platform-instance">{t("platform.instance")}</h2>
        {!instance ? (
          <p className="resource-note">{t("platform.instance.none")}</p>
        ) : (
          <>
            <div className="platform-turn">
              <p className={on ? "platform-state" : "platform-state platform-stopped"}>
                <Sign kind={on ? "fine" : "absent"} />
                {t(on ? "platform.instance.on" : "platform.instance.stopped")}
                <span className="resource-small">
                  {[
                    on ? stopsAt && t("platform.instance.stops", { time: clock(language, stopsAt), zone }) : starts ? t("platform.instance.startsItself", { when: startsWhen }) : t("platform.instance.waits"),
                    instance.said && t("environment.said", { said: instance.said }),
                  ]
                    .filter(Boolean)
                    .join(" · ")}
                </span>
              </p>
              {!on ? (
                <a className="automation-button" href={PLATFORM_TURN_ON_PATH}>
                  {t("platform.turnOn")}
                </a>
              ) : (
                !stopping && (
                  <button type="button" className="automation-button automation-tonal" disabled={busy} onClick={() => setStopping(true)}>
                    {t("platform.stop")}
                  </button>
                )
              )}
            </div>
            {on && stopping && (
              <div className="platform-confirm" role="group" aria-label={t("platform.stop.confirm")}>
                <p>
                  <strong>{t("platform.stop.confirm")}</strong> {t("platform.stop.about")}
                </p>
                <div className="automation-actions">
                  <button
                    type="button"
                    className="automation-button"
                    disabled={busy}
                    onClick={() => start(JSON.stringify({ kind: "shared instance", input: { on: false, hours: 0 } }))}
                  >
                    {t("platform.stop.yes")}
                  </button>
                  <button type="button" className="automation-button automation-tonal" disabled={busy} onClick={() => setStopping(false)}>
                    {t("automation.cancel")}
                  </button>
                </div>
              </div>
            )}
            {failed && (
              <p className="new-refused" role="alert">
                {t(failed.key, { vendor: t("connections.vendor.gcp") })} {failed.detail}
                {failed.link && (
                  <>
                    {" "}
                    <a href={CONNECTIONS_PATH}>{t("frame.warning.link")}</a>
                  </>
                )}
              </p>
            )}
            <dl className="resource-header">
              <div>
                <dt>{t("resource.column.name")}</dt>
                <dd>
                  <a href={resourcePath("platform", box.id, instance.id)}>{instance.name}</a>
                </dd>
              </div>
              <div>
                <dt>{t("environment.region")}</dt>
                <dd>{instance.region || t("overview.unknown")}</dd>
              </div>
              <div>
                <dt>{t("resource.field.size")}</dt>
                <dd>{word(instance.fields?.size) || t("overview.unknown")}</dd>
              </div>
              <div>
                <dt>{t("resource.field.engine")}</dt>
                <dd>{word(instance.fields?.engine) || t("overview.unknown")}</dd>
              </div>
              <div>
                <dt>{t("platform.address")}</dt>
                <dd>{address === "private" ? t("platform.address.private") : address ? t("platform.address.public") : t("overview.unknown")}</dd>
              </div>
              <div>
                <dt>{t("platform.shutdown")}</dt>
                <dd>
                  {!shutdown ? (
                    t("platform.shutdown.none")
                  ) : stopsAt ? (
                    <>
                      {t("platform.shutdown.daily", { time: clock(language, stopsAt) })}
                      {zone && <span className="resource-small">{zone}</span>}
                    </>
                  ) : (
                    [word(shutdown.fields?.when), zone].filter(Boolean).join(" ")
                  )}
                </dd>
              </div>
              <div>
                <dt>{t("platform.copy")}</dt>
                <dd>
                  {!copy ? (
                    <>
                      {t("platform.copy.none")} <a href={PLATFORM_COPY_PATH}>{t("platform.copy.create")}</a>
                    </>
                  ) : (
                    <>
                      {copiesAt ? t("platform.shutdown.daily", { time: clock(language, copiesAt) }) : word(copy.fields?.when)}
                      {lastCopies.map((line) => (
                        <span key={line} className="resource-small">
                          {line}
                        </span>
                      ))}
                    </>
                  )}
                </dd>
              </div>
              <div>
                <dt>{t("platform.start")}</dt>
                <dd>
                  {starts ? startsWhen : t("platform.start.off")}
                  <span className="resource-small">
                    <a href={PLATFORM_START_PATH}>{t("platform.start.change")}</a>
                  </span>
                </dd>
              </div>
              <div>
                <dt>{t("platform.cost")}</dt>
                <dd>
                  <a href={COSTS_PATH}>{cost}</a>
                  <span className="resource-small">{t("platform.cost.whole")}</span>
                </dd>
              </div>
            </dl>
          </>
        )}
      </section>

      <section aria-labelledby="platform-users">
        <h2 id="platform-users">{t("platform.users")}</h2>
        <p className="resource-note">{t("platform.users.about")}</p>
        {users === null ? (
          <p className="resource-note">{t("platform.users.unread")}</p>
        ) : users.length === 0 ? (
          <p className="resource-note">{t("platform.users.none")}</p>
        ) : (
          table(
            t("platform.users"),
            [
              ["first", t("domain.column.project")],
              ["second", t("domain.column.environment")],
              ["under", t("platform.users.region")],
              ["under", t("environment.column.status")],
            ],
            users.map(({ project, row }) => {
              const region = word(row.said?.region);
              // Far from the database: the data stays where the instance is.
              const far = !!instance?.region && !!region && region !== instance.region;
              return {
                key: `${project} ${row.name}`,
                cells: [
                  <a href={projectPath(project)}>{project}</a>,
                  <a href={environmentPath(project, row.name)}>{row.name}</a>,
                  <>
                    {region || t("overview.unknown")}
                    {far && <span className="resource-small platform-far">{t("platform.users.far", { region: instance?.region ?? "" })}</span>}
                  </>,
                  row.inCloud !== true ? (
                    <>
                      <Sign kind="absent" />
                      {t("overview.status.absent")}
                    </>
                  ) : instance && !on ? (
                    <>
                      <Sign kind="absent" />
                      {t("platform.users.offline")}
                    </>
                  ) : (
                    <>
                      <Sign kind="fine" />
                      {t("platform.users.online")}
                    </>
                  ),
                ],
              };
            }),
          )
        )}
      </section>

      <section aria-labelledby="platform-rest">
        <h2 id="platform-rest">{t("platform.rest")}</h2>
        {rest.length === 0 ? <p className="resource-note">{t("platform.rest.none")}</p> : resources(t("platform.rest"), rest, "platform")}
      </section>

      {outside.length > 0 && (
        <section aria-labelledby="platform-outside">
          <h2 id="platform-outside">{t("environment.notManaged")}</h2>
          <p className="resource-note">{t("environment.notManaged.about")}</p>
          {resources(t("environment.notManaged"), outside, null)}
        </section>
      )}
    </main>
  );
}
