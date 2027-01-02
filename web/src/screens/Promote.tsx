import { useState } from "react";
import { useI18n } from "../i18n/I18nProvider";
import { Before } from "./Before";
import { type Connection } from "./Connections";
import { Switch } from "./NewProject";
import { environmentPath, record, word, type CloudEnvironment } from "./Overview";
import { versionsOf, type Resource } from "./readings";
import { usePlan, useStart } from "./starting";
import { WhyNot } from "./WhyNot";
import "./resource.css";
import "./newproject.css";
import "./automation.css";
import "./promote.css";

// "Promote" (docs/layout.md, "Environment"): the button beside the title of
// an environment that receives its versions from another, and the box it
// opens under the header: each component with the version here and the
// version there, then what the task will do.
const PROMOTE_KEY = "aleogr.promote";

// An image the project keeps in a registry; the vendor's sample is not one.
const OURS = /^[a-z0-9-]+-docker\.pkg\.dev\/[a-z][a-z0-9-]+\/[a-z][a-z0-9-]*\/[a-z0-9._-]+(:[\w.-]+|@sha256:[0-9a-f]{64})$/;

// made: its program is in the environment; runs: with a version of the project.
type Line = { name: string; job: boolean; image: string; there: string; here: string; able: boolean; made: boolean; runs: boolean };

// The program of a component in an environment: its service or its job.
const programOf = (of: CloudEnvironment | undefined, project: string, name: string): Resource | undefined =>
  (of?.components ?? []).flatMap((c) => c.resources ?? []).find((r) => (r.kind === "service" || r.kind === "job") && r.name === `${project}-${name}`);
const versionIn = (r: Resource | undefined) => (r ? (versionsOf([r])[0] ?? "") : "");

export function promotable(project: string, components: unknown[], here: CloudEnvironment | undefined, there: CloudEnvironment | undefined): Line[] {
  return components
    .map(record)
    .filter((c) => ["service", "static", "job"].includes(word(c.kind)))
    .map((c) => {
      const name = word(c.name);
      const source = programOf(there, project, name);
      const target = programOf(here, project, name);
      const image = word(source?.fields?.version);
      const [from, now] = [versionIn(source), versionIn(target)];
      return { name, job: word(c.kind) === "job", image, there: from, here: now, able: OURS.test(image) && !!target && (from !== now || target.status !== "fine"), made: !!target, runs: OURS.test(word(target?.fields?.version)) };
    });
}

// Where the page of an environment opens with the box of its promotion open.
export const promotePath = (project: string, environment: string) => `${environmentPath(project, environment)}?promote`;

export function Promote({
  project,
  environment,
  from,
  region,
  confirm,
  repository,
  lines,
  connections,
  search = "",
  leave = (to: string) => window.location.assign(to),
  heading,
  beside,
}: {
  project: string;
  environment: string;
  from: string;
  region: string;
  // The environment asks for its own confirmation in the project file.
  confirm: boolean;
  repository: { owner: string; name: string };
  lines: Line[];
  connections: Connection[] | null;
  search?: string;
  leave?: (to: string) => void;
  heading: React.ReactNode;
  // Another button of the header, before this one.
  beside?: React.ReactNode;
}) {
  const { t } = useI18n();
  const { start, busy, failed, before } = useStart({ storage: PROMOTE_KEY, back: environmentPath(project, environment), vendor: "gcp", search, leave });
  const [open, setOpen] = useState(before !== null || failed !== null || new URLSearchParams(search).has("promote"));
  // The ones taken out by hand; all that can go are marked at first.
  const [out, setOut] = useState<string[]>([]);
  const [next, setNext] = useState(false);
  const [sure, setSure] = useState(false);
  const going = lines.filter((l) => l.able && !out.includes(l.name));

  const body = (confirmed: boolean) =>
    JSON.stringify({
      kind: "promote",
      input: {
        ...repository,
        project,
        environment,
        from,
        region,
        confirmed: confirmed || undefined,
        components: going.map((l) => ({ name: l.name, job: l.job || undefined, image: l.image, version: l.there, now: l.here || undefined })),
      },
    });
  const showing = before !== null || (next && going.length > 0);
  const planned = usePlan(before ?? (showing ? body(false) : ""));
  const plan = showing && planned.state === "read" ? planned.plan : null;
  const close = () => {
    setOpen(false);
    setNext(false);
    setSure(false);
    setOut([]);
  };
  const said = (version: string) => version || t("version.none");
  const title = t("promote.title", { from });

  return (
    <>
      <div className="promote-heading">
        <div>{heading}</div>
        {!open && (
          <div className="promote-buttons">
            {beside}
            <button type="button" className="automation-button" onClick={() => setOpen(true)}>
              {title}
            </button>
          </div>
        )}
      </div>
      {open && (
        <section className="promote-box" aria-label={title}>
          <h2>{title}</h2>
          {!showing && (
            <>
              <p className="new-about">{t("promote.about", { environment, from })}</p>
              <div className="environment-scroll" role="group" aria-label={t("promote.components")} tabIndex={0}>
                <table>
                  <thead>
                    <tr>
                      <th scope="col">{t("promote.column.component")}</th>
                      <th scope="col">{t("promote.column.version", { environment: from })}</th>
                      <th scope="col">{t("promote.column.version", { environment })}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {lines.map((l) => (
                      <tr key={l.name}>
                        <th scope="row">
                          <label className="promote-mark">
                            <input
                              type="checkbox"
                              checked={l.able && !out.includes(l.name)}
                              disabled={!l.able}
                              onChange={(e) => setOut(e.target.checked ? out.filter((n) => n !== l.name) : [...out, l.name])}
                            />
                            {l.name}
                          </label>
                        </th>
                        <td>{said(l.there)}</td>
                        <td>
                          {said(l.here)}
                          {l.there && l.there === l.here && <span className="environment-small">{t("promote.same")}</span>}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              {!lines.some((l) => l.able) && <p className="environment-note">{t("promote.nothing", { from, environment })}</p>}
            </>
          )}
          {showing && planned.state === "asking" && <p className="environment-note">{t("overview.reading")}</p>}
          {showing && (planned.state === "unread" || planned.state === "refused") && (
            <p className="new-refused" role="alert">
              {planned.state === "unread" ? t("starting.plan.unread") : `${t("starting.failed.invalid")} ${planned.detail}`}
            </p>
          )}
          {plan && (
            <>
              <Before plan={plan} connections={connections} />
              <p className="new-not">{t("promote.not", { environment })}</p>
              {confirm && before === null && (
                <div className="new-switches">
                  <Switch name={t("promote.confirm", { environment })} about={t("promote.confirm.about")} on={sure} onChange={setSure} />
                </div>
              )}
            </>
          )}
          {failed && (
            <p className="new-refused" role="alert">
              <WhyNot failed={failed} vendor="gcp" />
            </p>
          )}
          <div className="automation-actions">
            {!showing && (
              <button type="button" className="automation-button" disabled={going.length === 0} onClick={() => setNext(true)}>
                {t("promote.next")}
              </button>
            )}
            {plan && (
              <button type="button" className="automation-button" disabled={busy || (confirm && before === null && !sure)} onClick={() => start(before ?? body(sure))}>
                {t("automation.start")}
              </button>
            )}
            {before === null ? (
              <button type="button" className="automation-button automation-tonal" disabled={busy} onClick={close}>
                {t("automation.cancel")}
              </button>
            ) : (
              <a className="automation-button automation-tonal" href={environmentPath(project, environment)}>
                {t("automation.cancel")}
              </a>
            )}
          </div>
        </section>
      )}
    </>
  );
}

// What the Environment screen needs to offer it: the environment receives
// from another, and is in the cloud. Otherwise there is no button.
export function promotionOf(said: Record<string, unknown> | undefined): { from: string; confirm: boolean } | null {
  const versions = record(said?.versions);
  return word(versions.source) === "promoted" && word(versions.from) ? { from: word(versions.from), confirm: versions.confirm === true } : null;
}
