import { useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { CONNECTIONS_PATH } from "./Connections";
import { list, record, word } from "./Overview";
import { HIDDEN, Sign, flattened, signOf, useRead, versionsOf, type Resource as Read, type Stopped } from "./readings";
import "./signs.css";
import "./resource.css";

const KINDS = ["service", "job", "scheduled job", "static site", "database instance", "storage bucket", "secret", "image registry"];
const NOT_MANAGED = "/console/not-managed";
const PLATFORM = "/console/platform";
// The fields the console explains, in the order they show. The names of
// variables and of secrets have a table of their own.
const FIELDS = [
  "version",
  "addresses",
  "access",
  "ingress",
  "lastDeployment",
  "runs",
  "when",
  "timeZone",
  "lastRun",
  "lastResult",
  "engine",
  "on",
  "size",
  "format",
  "sizeBytes",
  "class",
  "created",
];
const MOMENTS = ["lastDeployment", "lastRun", "created"];
const LABELS = ["aleogr-project", "aleogr-environment", "aleogr-component", "aleogr-tenant", "aleogr-managed"];

// Where a resource sits: under an environment of a project, in the shared
// platform, or among what the console does not manage.
export type Place = { project: string; environment: string } | "platform" | null;
export type Asked = { place: Place; box: string; id: string };

// The address of the screen of a resource. The place is in the path and
// says where it sits; the box and the vendor's own name say which it is.
export function resourcePath(place: Place, box: string, id: string): string {
  const under =
    place === "platform" ? PLATFORM : place ? `/console/projects/${encodeURIComponent(place.project)}/${encodeURIComponent(place.environment)}` : NOT_MANAGED;
  return `${under}/resource?box=${encodeURIComponent(box)}&id=${encodeURIComponent(id)}`;
}

export function resourceAsked(path: string, search: string): Asked | null {
  const query = new URLSearchParams(search);
  const box = query.get("box") ?? "";
  const id = query.get("id") ?? "";
  if (!box || !id) return null;
  if (path === `${NOT_MANAGED}/resource`) return { place: null, box, id };
  if (path === `${PLATFORM}/resource`) return { place: "platform", box, id };
  const found = /^\/console\/projects\/([^/]+)\/([^/]+)\/resource$/.exec(path);
  if (!found) return null;
  try {
    return { place: { project: decodeURIComponent(found[1]), environment: decodeURIComponent(found[2]) }, box, id };
  } catch {
    return null;
  }
}

// The name of a resource before it is read: the end of the vendor's name.
export const shortName = (id: string) => id.slice(id.lastIndexOf("/") + 1);

type BoxAnswer = { resources?: Read[]; notRead?: { what: string; kind: string; why: string }[] };

export function Resource({ box, id, turn = 0 }: { box: string; id: string; turn?: number }) {
  const { t, language } = useI18n();
  const reading = useRead<BoxAnswer>(`/api/cloud/boxes/${encodeURIComponent(box)}/resources`, turn);

  const moment = (value: unknown) => {
    const when = new Date(word(value));
    return word(value) && !Number.isNaN(when.getTime()) ? new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" }).format(when) : "";
  };
  if (reading.state !== "read") {
    const vendor = t("connections.vendor.gcp");
    return (
      <main className="resource">
        <h1>{shortName(id)}</h1>
        {reading.state === "reading" ? (
          <p className="resource-note">{t("overview.reading")}</p>
        ) : (
          <p className="resource-note" role="alert">
            {t("environment.unread.cloud")} {t(`overview.unread.${reading.state as Stopped | "failed"}` as TextKey, { vendor })}
            {(reading.state === "not connected" || reading.state === "expired") && (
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
  const r = (reading.answer.resources ?? []).find((x) => x.id === id);
  if (!r) {
    return (
      <main className="resource">
        <h1>{shortName(id)}</h1>
        <p className="resource-note">{t("resource.none")}</p>
        {(reading.answer.notRead ?? []).map((n) => (
          <p key={n.what} className="resource-note">
            {t("environment.attention.notRead", { what: n.what, why: n.why })}
          </p>
        ))}
      </main>
    );
  }

  const labels = r.labels ?? {};
  const fields = r.fields ?? {};
  const sign = signOf(r.status);
  const known = ["fine", "needs attention", "stopped", "absent"].includes(r.status);
  // Whom it serves, by its labels.
  const serves = (
    [
      ["aleogr-component", "resource.serves.component"],
      ["aleogr-tenant", "resource.serves.tenant"],
      ["aleogr-environment", "resource.serves.environment"],
      ["aleogr-project", "resource.serves.project"],
    ] as const
  ).filter(([label]) => labels[label]);

  // Part 2: the fields the console explains, each in one sentence.
  const written = (name: string, value: unknown): string => {
    if (name === "version") return `${versionsOf([r]).join(", ") || t("version.none")} (${word(value)})`;
    if (MOMENTS.includes(name)) return moment(value) || word(value);
    if (name === "on" && typeof value === "boolean") return t(value ? "environment.detail.on" : "environment.detail.off");
    if (Array.isArray(value)) return value.map((v) => (typeof v === "string" ? v : JSON.stringify(v))).join(", ");
    return typeof value === "string" ? value : (JSON.stringify(value) ?? "");
  };
  const explained: { name: string; value: string; about: string }[] = [];
  if (r.region) explained.push({ name: t("environment.region"), value: r.region, about: t("resource.field.region.about") });
  for (const name of FIELDS) {
    const value = fields[name];
    if (value === undefined || value === null || value === "" || (Array.isArray(value) && value.length === 0)) continue;
    explained.push({ name: t(`resource.field.${name}` as TextKey), value: written(name, value), about: t(`resource.field.${name}.about` as TextKey) });
  }
  // A field the console does not explain yet still shows, by its own name.
  for (const [name, value] of Object.entries(fields)) {
    if (FIELDS.includes(name) || name === "variables" || name === "secrets") continue;
    explained.push({ name, value: written(name, value), about: "" });
  }

  // Part 3: names only. A value never leaves the service.
  const variables = list(fields.variables).map(word).filter(Boolean);
  const secrets = list(fields.secrets)
    .map(record)
    .filter((s) => word(s.name));
  const program = r.kind === "service" || r.kind === "job";

  return (
    <main className="resource">
      <h1>{r.name}</h1>
      <p className="resource-chips">
        <span>
          {KINDS.includes(r.kind) ? t(`resource.kind.${r.kind}` as TextKey) : t("resource.kind.other")}
          {r.vendorKind && ` (${r.vendorKind})`}
        </span>
        <span className={r.managed ? "resource-managed" : "resource-outside"}>{t(r.managed ? "resource.managed" : "resource.notManaged")}</span>
      </p>
      <dl className="resource-header">
        <div>
          <dt>{t("environment.column.status")}</dt>
          <dd>
            {sign && <Sign kind={sign} />}
            {t(`status.${known ? r.status : "unknown"}` as TextKey)}
            {r.said && <span className="resource-small">{t("environment.said", { said: r.said })}</span>}
          </dd>
        </div>
        <div>
          <dt>{t("resource.serves")}</dt>
          <dd>
            {serves.length === 0
              ? t("resource.serves.none")
              : serves.map(([label, key]) => (
                  <span key={label} className="resource-line">
                    {t(key, { name: labels[label] })}
                  </span>
                ))}
          </dd>
        </div>
        <div>
          <dt>{t("environment.box")}</dt>
          <dd>{box}</dd>
        </div>
        {r.link && (
          <div>
            <dt>{t("resource.vendor")}</dt>
            <dd>
              <a href={r.link} target="_blank" rel="noreferrer">
                {t("resource.vendor.open")}
              </a>
            </dd>
          </div>
        )}
      </dl>

      <section aria-labelledby="resource-fields">
        <h2 id="resource-fields">{t("resource.fields")}</h2>
        {explained.length === 0 ? (
          <p className="resource-note">{t("resource.fields.none")}</p>
        ) : (
          <div className="resource-scroll" role="group" aria-label={t("resource.fields")} tabIndex={0}>
            <table className="resource-explained">
              <thead>
                <tr>
                  <th scope="col">{t("resource.column.field")}</th>
                  <th scope="col">{t("resource.column.value")}</th>
                  <th scope="col">{t("resource.column.about")}</th>
                </tr>
              </thead>
              <tbody>
                {explained.map((f) => (
                  <tr key={f.name}>
                    <th scope="row">{f.name}</th>
                    <td>{f.value}</td>
                    <td className="resource-about">{f.about}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      {program && (
        <section aria-labelledby="resource-variables">
          <h2 id="resource-variables">{t("resource.variables")}</h2>
          <p className="resource-note">{t("resource.variables.about")}</p>
          {variables.length + secrets.length === 0 ? (
            <p className="resource-note">{t("resource.variables.none")}</p>
          ) : (
            <div className="resource-scroll" role="group" aria-label={t("resource.variables")} tabIndex={0}>
              <table>
                <thead>
                  <tr>
                    <th scope="col">{t("resource.column.name")}</th>
                    <th scope="col">{t("environment.column.kind")}</th>
                    <th scope="col">{t("resource.column.value")}</th>
                  </tr>
                </thead>
                <tbody>
                  {variables.map((name) => (
                    <tr key={`variable ${name}`}>
                      <th scope="row">{name}</th>
                      <td>{t("resource.variable")}</td>
                      <td>{t("resource.neverShown")}</td>
                    </tr>
                  ))}
                  {secrets.map((s) => (
                    <tr key={`secret ${word(s.name)}`}>
                      <th scope="row">{word(s.name)}</th>
                      <td>{t("resource.kind.secret")}</td>
                      <td>
                        {t("resource.neverShown")}
                        {word(s.secret) && <span className="resource-small">{t("resource.secret.keptIn", { secret: word(s.secret) })}</span>}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      )}

      <Labels labels={labels} />
      <Properties properties={r.properties} />
    </main>
  );
}


// Part 4: every label, each with its meaning. A DNS record has the same
// part: its labels are read from the mark the console leaves on it.
export function Labels({ labels }: { labels: Record<string, string> }) {
  const { t } = useI18n();
  return (
    <section aria-labelledby="resource-labels">
      <h2 id="resource-labels">{t("resource.labels")}</h2>
      {Object.keys(labels).length === 0 ? (
        <p className="resource-note">{t("resource.labels.none")}</p>
      ) : (
        <div className="resource-scroll" role="group" aria-label={t("resource.labels")} tabIndex={0}>
          <table className="resource-explained">
            <thead>
              <tr>
                <th scope="col">{t("resource.column.label")}</th>
                <th scope="col">{t("resource.column.value")}</th>
                <th scope="col">{t("resource.column.about")}</th>
              </tr>
            </thead>
            <tbody>
              {Object.entries(labels)
                .sort(([a], [b]) => a.localeCompare(b))
                .map(([name, value]) => (
                  <tr key={name}>
                    <th scope="row">{name}</th>
                    <td>{value}</td>
                    <td className="resource-about">{t(LABELS.includes(name) ? (`resource.label.${name}` as TextKey) : "resource.label.other")}</td>
                  </tr>
                ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

// Part 5: everything the vendor returned, folded, with a filter, and as
// the vendor returned it.
export function Properties({ properties }: { properties: unknown }) {
  const { t } = useI18n();
  const [filter, setFilter] = useState("");
  // A value the service took out is written in words.
  const shown = (value: string) => (value === HIDDEN ? t("resource.neverShown") : value);
  const all = flattened(properties);
  const wanted = filter.trim().toLowerCase();
  const matching = wanted ? all.filter(([path, value]) => path.toLowerCase().includes(wanted) || shown(value).toLowerCase().includes(wanted)) : all;
  const returned = JSON.stringify(properties ?? {}, null, 2).split(JSON.stringify(HIDDEN)).join(JSON.stringify(t("resource.neverShown")));
  return (
    <section aria-labelledby="resource-all">
      <h2 id="resource-all">{t("resource.all")}</h2>
      <p className="resource-note">{t("resource.all.about")}</p>
      <details className="resource-fold">
        <summary>{t("resource.all.count", { count: all.length })}</summary>
        <label className="resource-filter">
          {t("resource.filter")}
          <input type="search" value={filter} onChange={(e) => setFilter(e.target.value)} />
        </label>
        {wanted && <p className="resource-note">{t("resource.filter.count", { count: matching.length, total: all.length })}</p>}
        <div className="resource-scroll" role="group" aria-label={t("resource.all")} tabIndex={0}>
          <table>
            <thead>
              <tr>
                <th scope="col">{t("resource.column.property")}</th>
                <th scope="col">{t("resource.column.value")}</th>
              </tr>
            </thead>
            <tbody>
              {matching.map(([path, value]) => (
                <tr key={path}>
                  <th scope="row" className="resource-path">
                    {path}
                  </th>
                  <td>{shown(value)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </details>
      <details className="resource-fold">
        <summary>{t("resource.returned")}</summary>
        <pre>{returned}</pre>
      </details>
    </section>
  );
}
