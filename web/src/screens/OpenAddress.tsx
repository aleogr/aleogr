import { useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import type { Connection } from "./Connections";
import { Field, Switch } from "./NewProject";
import { DOMAIN, DOORS_API, PROJECTS_API, doorOf, environmentPath, list, projectName, record, word, type DoorsAnswer, type ProjectsAnswer } from "./Overview";
import { Screen } from "./PlatformTasks";
import { useRead, type Stopped } from "./readings";
import { usePlan, useStart } from "./starting";

// The last part of a launch (docs/layout.md, "Launching"): the address on
// the project's own domain opens to anyone, with the cost seen and the
// domain typed. "Close", on the screen of the environment, puts its guest
// list in front again. Both show what changes before anything does.
const OPEN_KIND = "open environment";
const CLOSE_KIND = "close environment";
export const OPEN_KEY = "aleogr.open";
export const CLOSE_KEY = "aleogr.close";

export const openPath = (project: string, environment: string) => `${environmentPath(project, environment)}/open`;
export const closePath = (project: string, environment: string) => `${environmentPath(project, environment)}/close`;
const launchPath = (project: string) => `/console/launch/${encodeURIComponent(project)}`;

const askedAt = (what: string) => (path: string) => {
  const found = new RegExp(`^/console/projects/([^/]+)/([^/]+)/${what}$`).exec(path);
  if (!found) return null;
  try {
    return { project: decodeURIComponent(found[1]), environment: decodeURIComponent(found[2]) };
  } catch {
    return null;
  }
};
// What a page was asked for: /console/projects/loja/prd/open.
export const openAsked = askedAt("open");
export const closeAsked = askedAt("close");

// What there is at the address before it opens, as the service tells it:
// sent back as it came.
export const openingApi = (project: string, environment: string, domain: string) => `/api/opening?${new URLSearchParams({ project, environment, domain })}`;
type OpeningAnswer = { has?: { guests: number; records: number; alias?: string } };

type Props = {
  project: string;
  environment: string;
  connections: Connection[] | null;
  search?: string;
  turn?: number;
  leave?: (to: string) => void;
};
type Note = { text: string; alert?: boolean } | null;

// What both pages read: the file, the domain in it and its door.
function useAddress({ project, environment, turn = 0 }: Props) {
  const { t } = useI18n();
  const projects = useRead<ProjectsAnswer>(PROJECTS_API, turn);
  const doors = useRead<DoorsAnswer>(DOORS_API, turn);
  const found = projects.state === "read" ? (projects.answer.projects ?? []).find((p) => p.file.valid && projectName(p) === project) : undefined;
  const content = record(found?.file.content);
  const said = list(content.environments)
    .map(record)
    .find((e) => word(e.name) === environment);
  const address = record(said?.address);
  const domain = word(address.kind) === "own" ? word(address.domain) : "";
  const standing = doors.state === "read" ? (doors.answer.doors ?? []) : [];
  const unread = (state: string, vendor: "github" | "cloudflare"): Note =>
    state === "reading"
      ? { text: t("overview.reading") }
      : state === "read"
        ? null
        : { text: t(`overview.unread.${state as "failed" | Stopped}` as TextKey, { vendor: t(`connections.vendor.${vendor}`) }), alert: true };
  return {
    found,
    content,
    said,
    domain,
    door: doorOf(standing, project, environment, domain),
    // The clean alias sends the visitor to the domain.
    away: !!doorOf(standing, project, environment, `${project}.${DOMAIN}`)?.to,
    under: [word(content.displayName) || project, found && `${found.repository.owner}/${found.repository.name}`].filter(Boolean).join(" · "),
    unread,
    note:
      unread(projects.state, "github") ??
      (!domain ? { text: t("open.none"), alert: true } : null) ??
      unread(doors.state, "cloudflare") ??
      (!doorOf(standing, project, environment, domain) ? { text: t("open.notMade", { domain }), alert: true } : null),
  };
}

export function OpenAddress(props: Props) {
  const { project, environment, connections, search = "", turn = 0, leave = (to: string) => window.location.assign(to) } = props;
  const { t } = useI18n();
  const { found, content, said, domain, door, under, unread, note: first } = useAddress(props);
  const reads = !first && !!door?.closed;
  const opening = useRead<OpeningAnswer>(reads ? openingApi(project, environment, domain) : "", turn);
  const { start, busy, failed, before } = useStart({ storage: OPEN_KEY, back: openPath(project, environment), vendor: "gcp", search, leave });
  const [seen, setSeen] = useState(false);
  const [typed, setTyped] = useState("");

  // A static site is a service too (decision 57).
  const services = list(content.components)
    .map(record)
    .filter((c) => word(c.kind) === "service" || word(c.kind) === "static");
  const has = opening.state === "read" ? opening.answer.has : undefined;
  // On the way back from the vendor, what was shown is what starts.
  const note: Note = before
    ? null
    : (first ??
      (!door?.closed ? { text: t("open.already", { domain }) } : null) ??
      (opening.state === "failed" && opening.said ? { text: t("open.unread", { domain, why: opening.said }), alert: true } : null) ??
      unread(opening.state, "cloudflare"));
  const body =
    before ??
    (note || !has
      ? ""
      : JSON.stringify({
          kind: OPEN_KIND,
          input: {
            owner: found?.repository.owner,
            name: found?.repository.name,
            project,
            environment,
            domain,
            door: Object.fromEntries(services.filter((c) => ["main", "path"].includes(word(c.address))).map((c) => [word(c.name), word(c.address)])),
            services: services.map((c) => word(c.name)),
            instances: Number(said?.instances) || 0,
            has,
          },
        }));
  const planned = usePlan(body);

  return (
    <Screen
      title={t("open.title", { name: environment })}
      under={under}
      about={
        note ? null : (
          <>
            <b>{t("open.part")}</b> {t("open.about", { domain })}
          </>
        )
      }
      note={note}
      planned={planned}
      connections={connections}
      agree={
        <div className="new-switches">
          <Switch name={t("launch.seen")} about={t("launch.seen.about")} on={seen} onChange={setSeen} />
        </div>
      }
      not={null}
      failed={failed}
      ready={seen && domain !== "" && typed.trim().toLowerCase() === domain}
      busy={busy}
      action={t("launch.open")}
      onStart={() => start(body)}
      back={launchPath(project)}
      backText="launch.back"
    >
      <Field label={t("remove.type", { name: domain })}>
        <input type="text" autoComplete="off" autoCapitalize="none" spellCheck={false} value={typed} onChange={(e) => setTyped(e.target.value)} />
      </Field>
      <p className="new-not">{t("open.back", { name: environment })}</p>
    </Screen>
  );
}

export function CloseAddress(props: Props) {
  const { project, environment, connections, search = "", leave = (to: string) => window.location.assign(to) } = props;
  const { t } = useI18n();
  const { found, domain, door, away, under, note: first } = useAddress(props);
  const { start, busy, failed, before } = useStart({ storage: CLOSE_KEY, back: closePath(project, environment), vendor: "gcp", search, leave });
  const note: Note = before ? null : (first ?? (door?.closed ? { text: t("close.already", { name: environment }) } : null));
  const body =
    before ??
    (note ? "" : JSON.stringify({ kind: CLOSE_KIND, input: { owner: found?.repository.owner, name: found?.repository.name, project, environment, domain, alias: away } }));
  const planned = usePlan(body);
  const title = t("close.title", { name: environment });
  return (
    <Screen
      title={title}
      under={under}
      about={note ? null : t("close.about", { domain })}
      note={note}
      planned={planned}
      connections={connections}
      not={t("close.not", { name: environment })}
      failed={failed}
      ready
      busy={busy}
      action={title}
      onStart={() => start(body)}
      back={environmentPath(project, environment)}
      backText="initialize.back"
    />
  );
}
