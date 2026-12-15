import { type ReactNode } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { CONNECTIONS_PATH } from "./Connections";
import { CLOUD_API, environmentPath, type CloudAnswer } from "./Overview";
import { Sign, signOf, useRead, type Read, type Resource, type Stopped } from "./readings";
import { resourcePath } from "./Resource";
import "./signs.css";
import "./notmanaged.css";

export const NOT_MANAGED_PATH = "/console/not-managed";
export const REPOSITORIES_API = "/api/repositories";
export const DNS_API = "/api/dns";
const DOMAIN_PATH = "/console/domain";
const PLATFORM_PATH = "/console/platform";
// The project of the labels that is the shared platform, and not a project.
const PLATFORM = "shared";
const KINDS = ["service", "job", "scheduled job", "static site", "database instance", "storage bucket", "secret", "image registry"];

type Box = { id: string; name?: string; link?: string; where?: string };
type Loose = { box: Box; resources?: Resource[]; notRead?: { what: string; kind: string; why: string }[] };
type Repository = { id: string; name: string; owner: string; link?: string; visibility?: string; lastChange?: string; managed?: boolean };
export type RepositoriesAnswer = { repositories?: Repository[] };
export type DnsAnswer = { domain?: string; count?: { records: number; managed: number; notManaged: number } };

export function NotManaged({ turn = 0 }: { turn?: number }) {
  const { t, language } = useI18n();
  const cloud = useRead<CloudAnswer>(CLOUD_API, turn);
  const repositories = useRead<RepositoriesAnswer>(REPOSITORIES_API, turn);
  const dns = useRead<DnsAnswer>(DNS_API, turn);

  const day = (value: string | undefined) => {
    const when = new Date(value ?? "");
    return value && !Number.isNaN(when.getTime()) ? new Intl.DateTimeFormat(language, { dateStyle: "medium" }).format(when) : t("overview.unknown");
  };
  const kind = (r: Resource) => (
    <>
      {KINDS.includes(r.kind) ? t(`resource.kind.${r.kind}` as TextKey) : t("resource.kind.other")}
      {r.vendorKind && <span className="notmanaged-small">{r.vendorKind}</span>}
    </>
  );
  const status = (r: Resource) => {
    const sign = signOf(r.status);
    const known = ["fine", "needs attention", "stopped", "absent"].includes(r.status);
    return (
      <>
        {sign && <Sign kind={sign} />}
        {t(`status.${known ? r.status : "unknown"}` as TextKey)}
        {r.said && <span className="notmanaged-small">{t("environment.said", { said: r.said })}</span>}
      </>
    );
  };

  // What the cloud has that the console does not manage.
  const read = cloud.state === "read" ? cloud.answer : null;
  const boxes = ((read?.notManaged ?? []) as Loose[]).slice().sort((a, b) => (a.box.name || a.box.id).localeCompare(b.box.name || b.box.id));
  // Resources without the labels inside boxes the console manages.
  const loose = (read?.projects ?? []).flatMap((p) =>
    (p.environments ?? []).flatMap((e) =>
      (e.notManaged ?? []).map((r) => ({
        r,
        box: e.box.id,
        place: p.name === PLATFORM ? null : { project: p.name, environment: e.name },
      })),
    ),
  );
  const without = repositories.state === "read" ? (repositories.answer.repositories ?? []).filter((r) => !r.managed) : [];
  const records = dns.state === "read" ? (dns.answer.count?.notManaged ?? 0) : 0;
  const resources = boxes.reduce((n, b) => n + (b.resources ?? []).length, 0) + loose.length;

  // Why something was not read, with the way to Connections when it helps.
  const unread = (reading: Read<unknown>, vendor: "gcp" | "github" | "cloudflare", what: TextKey) =>
    reading.state !== "read" &&
    reading.state !== "reading" && (
      <p key={vendor} className="notmanaged-note" role="alert">
        {t("notManaged.unread", { what: t(what) })} {t(`overview.unread.${reading.state as Stopped | "failed"}` as TextKey, { vendor: t(`connections.vendor.${vendor}`) })}
        {(reading.state === "not connected" || reading.state === "expired") && (
          <>
            {" "}
            <a href={CONNECTIONS_PATH}>{t("frame.warning.link")}</a>
          </>
        )}
      </p>
    );
  const counts: [string, Read<unknown>, number][] = [
    [t("notManaged.count.boxes"), cloud, boxes.length],
    [t("notManaged.count.resources"), cloud, resources],
    [t("notManaged.count.repositories"), repositories, without.length],
    [t("notManaged.count.records"), dns, records],
  ];
  const reading = [cloud, repositories, dns].some((x) => x.state === "reading");
  const allRead = [cloud, repositories, dns].every((x) => x.state === "read");
  const nothing = boxes.length + loose.length + without.length + records === 0;

  const table = (label: string, head: string[], rows: { key: string; cells: ReactNode[] }[]) => (
    <div className="notmanaged-scroll" role="group" aria-label={label} tabIndex={0}>
      <table>
        <thead>
          <tr>
            {head.map((h) => (
              <th key={h} scope="col">
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={row.key}>
              <th scope="row">{row.cells[0]}</th>
              {row.cells.slice(1).map((c, i) => (
                <td key={i}>{c}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );

  return (
    <main className="notmanaged">
      <h1>{t("place.notManaged")}</h1>
      <p className="notmanaged-note">{t("notManaged.about")}</p>
      <dl className="notmanaged-counts">
        {counts.map(([name, source, count]) => (
          <div key={name}>
            <dt>{name}</dt>
            <dd>{source.state === "read" ? count : source.state === "reading" ? t("overview.reading") : t("notManaged.notRead")}</dd>
          </div>
        ))}
      </dl>
      {unread(cloud, "gcp", "notManaged.what.cloud")}
      {unread(repositories, "github", "notManaged.what.repositories")}
      {unread(dns, "cloudflare", "notManaged.what.records")}
      {!reading && nothing && <p className="notmanaged-note">{t(allRead ? "notManaged.none" : "notManaged.none.read")}</p>}

      {boxes.length > 0 && (
        <section aria-labelledby="notmanaged-boxes">
          <h2 id="notmanaged-boxes">{t("notManaged.boxes")}</h2>
          <p className="notmanaged-note">{t("notManaged.boxes.about")}</p>
          {boxes.map((b) => (
            <details key={b.box.id} className="notmanaged-box">
              <summary>
                <h3>{b.box.name || b.box.id}</h3>
                <span className="notmanaged-chips">
                  {b.box.name && b.box.name !== b.box.id && <span>{b.box.id}</span>}
                  {b.box.where && <span>{t("notManaged.box.where", { where: b.box.where })}</span>}
                  <span>{t("notManaged.box.resources", { count: (b.resources ?? []).length })}</span>
                </span>
              </summary>
              {b.box.link && (
                <p className="notmanaged-note">
                  <a href={b.box.link} target="_blank" rel="noreferrer">
                    {t("notManaged.box.open")}
                  </a>
                </p>
              )}
              {(b.notRead ?? []).map((n) => (
                <p key={n.what} className="notmanaged-note">
                  {t("environment.attention.notRead", { what: n.what, why: n.why })}
                </p>
              ))}
              {(b.resources ?? []).length === 0 ? (
                <p className="notmanaged-note">{t("notManaged.box.empty")}</p>
              ) : (
                table(
                  t("notManaged.box.of", { name: b.box.name || b.box.id }),
                  [t("environment.column.resource"), t("environment.column.kind"), t("environment.region"), t("environment.column.status")],
                  (b.resources ?? []).map((r) => ({
                    key: r.id,
                    cells: [<a href={resourcePath(null, b.box.id, r.id)}>{r.name}</a>, kind(r), r.region ?? "", status(r)],
                  })),
                )
              )}
            </details>
          ))}
        </section>
      )}

      {loose.length > 0 && (
        <section aria-labelledby="notmanaged-loose">
          <h2 id="notmanaged-loose">{t("notManaged.loose")}</h2>
          <p className="notmanaged-note">{t("notManaged.loose.about")}</p>
          {table(
            t("notManaged.loose"),
            [t("environment.column.resource"), t("environment.column.kind"), t("notManaged.column.where"), t("environment.column.status")],
            loose.map(({ r, box, place }) => ({
              key: `${box} ${r.id}`,
              cells: [
                <a href={resourcePath(place, box, r.id)}>{r.name}</a>,
                kind(r),
                place ? <a href={environmentPath(place.project, place.environment)}>{`${place.project} · ${place.environment}`}</a> : <a href={PLATFORM_PATH}>{t("place.platform")}</a>,
                status(r),
              ],
            })),
          )}
        </section>
      )}

      {without.length > 0 && (
        <section aria-labelledby="notmanaged-repositories">
          <h2 id="notmanaged-repositories">{t("notManaged.repositories")}</h2>
          <p className="notmanaged-note">{t("notManaged.repositories.about")}</p>
          {table(
            t("notManaged.repositories"),
            [t("overview.repository"), t("notManaged.column.visibility"), t("notManaged.column.lastChange")],
            without.map((r) => ({
              key: r.id || `${r.owner}/${r.name}`,
              cells: [
                r.link ? (
                  <a href={r.link} target="_blank" rel="noreferrer">{`${r.owner}/${r.name}`}</a>
                ) : (
                  `${r.owner}/${r.name}`
                ),
                r.visibility === "private" || r.visibility === "public" ? t(`project.visibility.${r.visibility}`) : (r.visibility ?? t("overview.unknown")),
                day(r.lastChange),
              ],
            })),
          )}
        </section>
      )}

      {records > 0 && (
        <section aria-labelledby="notmanaged-records">
          <h2 id="notmanaged-records">{t("notManaged.records")}</h2>
          <p className="notmanaged-note">
            {t("notManaged.records.count", { count: records, domain: (dns.state === "read" && dns.answer.domain) || "" })}{" "}
            <a href={DOMAIN_PATH}>{t("notManaged.records.see")}</a>
          </p>
        </section>
      )}
    </main>
  );
}
