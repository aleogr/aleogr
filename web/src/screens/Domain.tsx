import { useState, type ReactNode } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { CONNECTIONS_PATH } from "./Connections";
import { CLOUD_API, PROJECTS_API, environmentPath, joined, projectPath, type CloudAnswer, type ProjectsAnswer } from "./Overview";
import { useRead, type Read, type Stopped } from "./readings";
import { Explained, Labels, Properties } from "./Resource";
import "./resource.css";
import "./domain.css";

export const DOMAIN_PATH = "/console/domain";
export const DNS_API = "/api/dns";
const RECORD_PATH = `${DOMAIN_PATH}/record`;
// The project of the labels that is the shared platform, and not a project.
const PLATFORM = "shared";
// The order the groups show in; what the console could not classify is last.
const PURPOSES = ["domain proof", "e-mail", "project address", "other"] as const;
type Purpose = (typeof PURPOSES)[number];
// The types of record that are an address.
const ADDRESSES = ["A", "AAAA", "CNAME"];
// What a column of a table of records is, for a narrow window: see table().
type Column = "name" | "type" | "content" | "managed" | "wide";

export type DnsRecord = {
  id: string;
  link?: string;
  name: string;
  type: string;
  content: string;
  ttl?: number;
  proxied?: boolean;
  purpose: string;
  why?: string;
  labels?: Record<string, string>;
  managed?: boolean;
  properties?: unknown;
};
export type DnsAnswer = {
  domain?: string;
  vendor?: string;
  groups?: { purpose: string; records?: DnsRecord[] }[];
  count?: { records: number; managed: number; notManaged: number };
  // How the reading of the doors of the console went: a record the vendor
  // made for a door is managed because the door is.
  doors?: string;
};

// The address of the screen of one record. The name is there only for the
// path of the top bar, before the record is read.
export function recordPath(id: string, name: string): string {
  return `${RECORD_PATH}?id=${encodeURIComponent(id)}&name=${encodeURIComponent(name)}`;
}

export function recordAsked(path: string, search: string): { id: string; name: string } | null {
  if (path !== RECORD_PATH) return null;
  const query = new URLSearchParams(search);
  const id = query.get("id") ?? "";
  return id ? { id, name: query.get("name") ?? "" } : null;
}

const recordsOf = (answer: DnsAnswer): DnsRecord[] => (answer.groups ?? []).flatMap((g) => g.records ?? []);
const same = (a: string, b: string) => a.toLowerCase().replace(/\.$/, "") === b.toLowerCase().replace(/\.$/, "");

// Why the records were not read, with the way to Connections when it helps.
function Unread({ reading }: { reading: Read<unknown> }) {
  const { t } = useI18n();
  if (reading.state === "reading") return <p className="resource-note">{t("overview.reading")}</p>;
  return (
    <p className="resource-note" role="alert">
      {t("domain.unread")} {t(`overview.unread.${reading.state as Stopped | "failed"}` as TextKey, { vendor: t("connections.vendor.cloudflare") })}
      {(reading.state === "not connected" || reading.state === "expired") && (
        <>
          {" "}
          <a href={CONNECTIONS_PATH}>{t("frame.warning.link")}</a>
        </>
      )}
    </p>
  );
}

export function Domain({ turn = 0 }: { turn?: number }) {
  const { t } = useI18n();
  const dns = useRead<DnsAnswer>(DNS_API, turn);
  const projects = useRead<ProjectsAnswer>(PROJECTS_API, turn);
  const cloud = useRead<CloudAnswer>(CLOUD_API, turn);
  // Which project the addresses are filtered by: "" is all of them.
  const [only, setOnly] = useState("");

  if (dns.state !== "read") {
    return (
      <main className="resource domain">
        <h1>{t("place.domain")}</h1>
        <Unread reading={dns} />
      </main>
    );
  }
  const answer = dns.answer;
  const domain = answer.domain ?? "";
  const records = recordsOf(answer);
  const count = answer.count ?? { records: records.length, managed: records.filter((r) => r.managed).length, notManaged: records.filter((r) => !r.managed).length };
  const link = records.find((r) => r.link)?.link;
  const vendor = answer.vendor === "cloudflare" ? t("connections.vendor.cloudflare") : (answer.vendor ?? "");
  const of = (purpose: Purpose) =>
    records
      .filter((r) => (PURPOSES.includes(r.purpose as Purpose) ? r.purpose === purpose : purpose === "other"))
      .sort((a, b) => a.name.localeCompare(b.name) || a.type.localeCompare(b.type) || a.content.localeCompare(b.content));

  // Part 2: what the records and the cloud say that does not match.
  const attention: { key: string; text: string; to?: string }[] = [];
  const compared = projects.state === "read" && cloud.state === "read";
  if (projects.state === "read" && cloud.state === "read") {
    const inCloud = cloud.answer.projects ?? [];
    for (const block of joined(projects.answer, cloud.answer)) {
      for (const row of block.rows) {
        // Only an address under this domain has its record here.
        if (row.inCloud !== true || !row.address || !(same(row.address, domain) || row.address.toLowerCase().endsWith(`.${domain.toLowerCase()}`))) continue;
        if (records.some((r) => ADDRESSES.includes(r.type.toUpperCase()) && same(r.name, row.address ?? ""))) continue;
        attention.push({
          key: `address ${block.name} ${row.name}`,
          text: t("domain.attention.noRecord", { project: block.name, environment: row.name, address: row.address }),
          to: environmentPath(block.name, row.name),
        });
      }
    }
    for (const r of records) {
      const project = r.labels?.["aleogr-project"];
      const environment = r.labels?.["aleogr-environment"];
      if (!r.managed || !project || !environment || project === PLATFORM) continue;
      if (inCloud.some((p) => p.name === project && (p.environments ?? []).some((e) => e.name === environment))) continue;
      attention.push({ key: `record ${r.id}`, text: t("domain.attention.notInCloud", { name: r.name, project, environment }), to: recordPath(r.id, r.name) });
    }
  }
  const comparing = projects.state === "reading" || cloud.state === "reading";

  const yesNo = (r: DnsRecord) => t(r.managed ? "domain.yes" : "domain.no");
  // The name leads to the screen of the record. What the record is for is one
  // sentence, shown in a tip when the pointer is over the name or the name
  // has the focus; it has no column, which leaves the width for the content.
  const name = (r: DnsRecord) =>
    r.why ? (
      <span className="domain-named">
        <a href={recordPath(r.id, r.name)} aria-describedby={`domain-tip-${r.id}`}>
          {r.name}
        </a>
        <span role="tooltip" id={`domain-tip-${r.id}`} className="domain-tip">
          {r.why}
        </span>
      </span>
    ) : (
      <a href={recordPath(r.id, r.name)}>{r.name}</a>
    );
  // A table of records. Each column has a kind, which says what a narrow
  // window does with it: the name, the type and "managed" share the width,
  // the content goes to a line of its own below them, and the rest is left
  // for the screen of the record. The roles are written out because a row
  // that folds is no longer laid out as a table.
  const table = (label: string, head: [Column, string][], rows: { key: string; cells: ReactNode[] }[]) => (
    <div className="resource-scroll domain-records" role="group" aria-label={label} tabIndex={0}>
      <table role="table">
        <thead role="rowgroup">
          <tr role="row">
            {head.map(([kind, h]) => (
              <th key={h} scope="col" role="columnheader" className={`domain-${kind}`}>
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody role="rowgroup">
          {rows.map((row) => (
            <tr key={row.key} role="row">
              <th scope="row" role="rowheader" className={`domain-${head[0][0]}`}>
                {row.cells[0]}
              </th>
              {row.cells.slice(1).map((c, i) => (
                <td key={i} role="cell" className={`domain-${head[i + 1][0]}`}>
                  {c}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
  // Domain proofs, e-mail and other: the same columns.
  const plain = (purpose: Purpose) => {
    const group = of(purpose);
    // What the console could not classify is absent when there is none.
    if (purpose === "other" && group.length === 0) return null;
    const title = t(`domain.group.${purpose}` as TextKey);
    return (
      <section key={purpose} aria-labelledby={`domain-${purpose.replace(/\W/g, "-")}`}>
        <h2 id={`domain-${purpose.replace(/\W/g, "-")}`}>{title}</h2>
        <p className="resource-note">{t(`domain.group.${purpose}.about` as TextKey)}</p>
        {group.length === 0 ? (
          <p className="resource-note">{t("domain.group.none")}</p>
        ) : (
          table(
            title,
            [
              ["name", t("resource.column.name")],
              ["type", t("domain.column.type")],
              ["content", t("domain.column.content")],
              ["managed", t("domain.column.managed")],
            ],
            group.map((r) => ({ key: r.id, cells: [name(r), r.type, r.content, yesNo(r)] })),
          )
        )}
      </section>
    );
  };

  // Project addresses, with the filter by project that is always there.
  const addresses = of("project address");
  const named = [...new Set(addresses.map((r) => (r.managed && r.labels?.["aleogr-project"]) || "").filter(Boolean))].sort();
  const NONE = " ";
  const projectOf = (r: DnsRecord) => (r.managed && r.labels?.["aleogr-project"]) || "";
  const shown = addresses.filter((r) => only === "" || (only === NONE ? projectOf(r) === "" : projectOf(r) === only));
  const addressesTitle = t("domain.group.project address");

  return (
    <main className="resource domain">
      <h1>{domain || t("place.domain")}</h1>
      <p className="resource-note">{t("domain.about")}</p>
      <dl className="resource-header">
        <div>
          <dt>{t("domain.provider")}</dt>
          <dd>{vendor}</dd>
        </div>
        <div>
          <dt>{t("domain.count.records")}</dt>
          <dd>{count.records}</dd>
        </div>
        <div>
          <dt>{t("domain.count.managed")}</dt>
          <dd>{count.managed}</dd>
        </div>
        <div>
          <dt>{t("domain.count.notManaged")}</dt>
          <dd>{count.notManaged}</dd>
        </div>
        {link && (
          <div>
            <dt>{t("resource.vendor")}</dt>
            <dd>
              <a href={link} target="_blank" rel="noreferrer">
                {t("domain.open")}
              </a>
            </dd>
          </div>
        )}
      </dl>

      {attention.length > 0 && (
        <section aria-labelledby="domain-attention">
          <h2 id="domain-attention">{t("overview.attention")}</h2>
          <ul className="domain-attention">
            {attention.map((a) => (
              <li key={a.key}>{a.to ? <a href={a.to}>{a.text}</a> : a.text}</li>
            ))}
          </ul>
        </section>
      )}
      {!compared && !comparing && <p className="resource-note">{t("domain.attention.unchecked")}</p>}

      {plain("domain proof")}
      {plain("e-mail")}

      <section aria-labelledby="domain-addresses">
        <h2 id="domain-addresses">{addressesTitle}</h2>
        <p className="resource-note">{t("domain.group.project address.about")}</p>
        {dns.answer.doors === "not read" && (
          <p className="resource-note" role="alert">
            {t("domain.doors.unread")}
          </p>
        )}
        <label className="resource-filter">
          {t("domain.filter")}
          <select value={only} onChange={(e) => setOnly(e.target.value)}>
            <option value="">{t("domain.filter.all")}</option>
            {named.map((p) => (
              <option key={p} value={p}>
                {p}
              </option>
            ))}
            <option value={NONE}>{t("domain.filter.none")}</option>
          </select>
        </label>
        {only !== "" && <p className="resource-note">{t("resource.filter.count", { count: shown.length, total: addresses.length })}</p>}
        {shown.length === 0 ? (
          <p className="resource-note">{t("domain.group.none")}</p>
        ) : (
          table(
            addressesTitle,
            [
              ["name", t("resource.column.name")],
              ["type", t("domain.column.type")],
              ["content", t("domain.column.pointsTo")],
              ["wide", t("domain.column.proxy")],
              ["wide", t("domain.column.project")],
              ["wide", t("domain.column.environment")],
              ["managed", t("domain.column.managed")],
            ],
            shown.map((r) => {
              // A record that is not managed has neither project nor environment.
              const project = projectOf(r);
              const environment = (r.managed && r.labels?.["aleogr-environment"]) || "";
              return {
                key: r.id,
                cells: [
                  name(r),
                  r.type,
                  r.content,
                  r.proxied === undefined || r.proxied === null ? t("domain.proxy.none") : t(r.proxied ? "domain.proxy.on" : "domain.proxy.off"),
                  project && project !== PLATFORM ? <a href={projectPath(project)}>{project}</a> : project,
                  project && project !== PLATFORM && environment ? <a href={environmentPath(project, environment)}>{environment}</a> : environment,
                  yesNo(r),
                ],
              };
            }),
          )
        )}
      </section>

      {plain("other")}
    </main>
  );
}

// The screen of one record: the Resource screen for a DNS record
// (layout, screen 7), under Domain.
export function DomainRecord({ id, name, turn = 0 }: { id: string; name: string; turn?: number }) {
  const { t } = useI18n();
  const dns = useRead<DnsAnswer>(DNS_API, turn);

  if (dns.state !== "read") {
    return (
      <main className="resource domain">
        <h1>{name || t("domain.record")}</h1>
        <Unread reading={dns} />
      </main>
    );
  }
  const r = recordsOf(dns.answer).find((x) => x.id === id);
  if (!r) {
    return (
      <main className="resource domain">
        <h1>{name || t("domain.record")}</h1>
        <p className="resource-note">{t("domain.record.none")}</p>
      </main>
    );
  }
  const labels = r.labels ?? {};
  const purpose = PURPOSES.includes(r.purpose as Purpose) ? (r.purpose as Purpose) : "other";
  const address = purpose === "project address";
  const serves = (
    [
      ["aleogr-component", "resource.serves.component"],
      ["aleogr-tenant", "resource.serves.tenant"],
      ["aleogr-environment", "resource.serves.environment"],
      ["aleogr-project", "resource.serves.project"],
    ] as const
  ).filter(([label]) => labels[label]);
  const explained: { name: string; value: string; about: string }[] = [
    { name: t("domain.column.type"), value: r.type, about: t("domain.field.type.about") },
    { name: t(address ? "domain.column.pointsTo" : "domain.column.content"), value: r.content, about: t("domain.field.content.about") },
  ];
  if (r.proxied !== undefined && r.proxied !== null) {
    explained.push({ name: t("domain.column.proxy"), value: t(r.proxied ? "domain.proxy.on" : "domain.proxy.off"), about: t("domain.field.proxy.about") });
  }
  explained.push({ name: t("domain.field.ttl"), value: r.ttl ? t("domain.field.ttl.seconds", { seconds: r.ttl }) : t("domain.field.ttl.auto"), about: t("domain.field.ttl.about") });

  return (
    <main className="resource domain">
      <h1>{r.name}</h1>
      <p className="resource-chips">
        <span>{t("domain.record.kind", { type: r.type })}</span>
        <span className={r.managed ? "resource-managed" : "resource-outside"}>{t(r.managed ? "resource.managed" : "resource.notManaged")}</span>
      </p>
      <dl className="resource-header">
        <div>
          <dt>{t("domain.column.what")}</dt>
          <dd>
            {t(`domain.purpose.${purpose}` as TextKey)}
            {r.why && <span className="resource-small">{r.why}</span>}
          </dd>
        </div>
        <div>
          <dt>{t("resource.serves")}</dt>
          <dd>
            {serves.length === 0
              ? t("domain.record.serves.none")
              : serves.map(([label, key]) => (
                  <span key={label} className="resource-line">
                    {t(key, { name: labels[label] })}
                  </span>
                ))}
          </dd>
        </div>
        <div>
          <dt>{t("place.domain")}</dt>
          <dd>{dns.answer.domain ?? ""}</dd>
        </div>
        {r.link && (
          <div>
            <dt>{t("resource.vendor")}</dt>
            <dd>
              <a href={r.link} target="_blank" rel="noreferrer">
                {t("domain.open")}
              </a>
            </dd>
          </div>
        )}
      </dl>

      <section aria-labelledby="resource-fields">
        <h2 id="resource-fields">{t("resource.fields")}</h2>
        <Explained fields={explained} />
      </section>

      <Labels labels={labels} />
      <Properties properties={r.properties} />
    </main>
  );
}
