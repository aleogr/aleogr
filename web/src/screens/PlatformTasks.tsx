import { useMemo, useState, type ReactNode } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { Before } from "./Before";
import { type Connection, type Vendor } from "./Connections";
import { Field, Switch } from "./NewProject";
import { CLOUD_API, word, type CloudAnswer } from "./Overview";
import { useRead, type Resource, type Stopped } from "./readings";
import { usePlan, useStart, type Failed, type Planned } from "./starting";
import { WhyNot } from "./WhyNot";
import "./resource.css";
import "./newproject.css";
import "./automation.css";

// The tasks of the shared platform (docs/layout.md, "Shared platform"):
// creating it, and turning its instance on. Both cost, so both show the
// amount and wait for the switch before "Start" works.
export const PLATFORM_PATH = "/console/platform";
export const PLATFORM_CREATE_PATH = "/console/platform/create";
export const PLATFORM_TURN_ON_PATH = "/console/platform/turn-on";
export const PLATFORM_COPY_PATH = "/console/platform/copy";
export const PLATFORM_START_PATH = "/console/platform/start";
export const PLATFORM_READY_API = "/api/platform/ready";
// The project of the labels that is the shared platform, and not a project.
export const PLATFORM = "shared";
export const TURN_KEY = "aleogr.platform.turn";
const CREATE_KEY = "aleogr.platform.create";
const COPY_KEY = "aleogr.platform.copy";
// The vendor's page that tells how the role is given.
const ROLE_HELP = "https://cloud.google.com/vpc/docs/provisioning-shared-vpc";
const LETTERS = "abcdefghijklmnopqrstuvwxyz0123456789";

// The four characters that end the name of the box (decision 21).
export function drawn(): string {
  const numbers = new Uint32Array(4);
  crypto.getRandomValues(numbers);
  return Array.from(numbers, (n) => LETTERS[n % LETTERS.length]).join("");
}

export type ReadyAnswer = { share?: "yes" | "no" | "unknown"; exists?: boolean };

// What a shutdown that runs every day says: the hour and minute of
// "M H * * *". Any other schedule is shown as the vendor wrote it.
export function daily(when: string): { hour: number; minute: number } | null {
  const found = /^(\d{1,2}) (\d{1,2}) \* \* \*$/.exec(when.trim());
  if (!found) return null;
  const minute = Number(found[1]);
  const hour = Number(found[2]);
  return hour < 24 && minute < 60 ? { hour, minute } : null;
}

export function clock(language: string, at: { hour: number; minute: number }): string {
  return new Intl.DateTimeFormat(language, { timeStyle: "short", timeZone: "UTC" }).format(new Date(Date.UTC(2000, 0, 1, at.hour, at.minute)));
}

// How many hours from now until that time of the day, in that time zone.
export function hoursUntil(at: { hour: number; minute: number }, zone: string, now: Date): number {
  let parts: Intl.DateTimeFormatPart[];
  try {
    parts = new Intl.DateTimeFormat("en-GB", { timeZone: zone || "UTC", hour: "2-digit", minute: "2-digit", hourCycle: "h23" }).formatToParts(now);
  } catch {
    return 0;
  }
  const part = (type: string) => Number(parts.find((p) => p.type === type)?.value ?? 0);
  const left = (at.hour * 60 + at.minute - (part("hour") * 60 + part("minute")) + 1440) % 1440 || 1440;
  return Math.round((left / 60) * 100) / 100;
}

// A schedule that starts a workflow of the vendor: the nightly copy.
const startsWork = (r: Resource) => word(r.fields?.runs).includes("/workflows/");

// The automatic start among what the platform holds. It calls the same
// thing as the shutdown does: its name tells them apart (docs/naming.md).
const START = "aleogr-shared-start";
export function startOf(list: Resource[]): Resource | undefined {
  return list.find((r) => r.kind === "scheduled job" && r.name === START);
}

// The automatic shutdown among what the platform holds.
export function shutdownOf(list: Resource[]): Resource | undefined {
  return list.find((r) => r.kind === "scheduled job" && word(r.fields?.when) !== "" && !startsWork(r) && r.name !== START);
}

// The nightly copy among what the platform holds (decision 66).
export function copyOf(list: Resource[]): Resource | undefined {
  return list.find((r) => r.kind === "scheduled job" && startsWork(r));
}

export function Screen({
  title,
  under,
  about,
  note,
  planned,
  connections,
  not,
  top,
  children,
  after,
  middle,
  agree,
  failed,
  ready,
  busy,
  onStart,
  onAgain,
  danger,
  action,
  vendor = "gcp",
  back = PLATFORM_PATH,
  backText = "platform.back",
}: {
  title: string;
  under: string;
  about: ReactNode;
  note: { text: string; alert?: boolean } | null;
  planned: Planned;
  connections: Connection[] | null;
  not: string | null;
  // What is asked before the plan, and stays while the plan is asked again.
  top?: React.ReactNode;
  children?: React.ReactNode;
  // What explains the note, under it.
  after?: React.ReactNode;
  // What stands between what the task does and the access it needs.
  middle?: React.ReactNode;
  // What is confirmed beside the cost of a removal, when it has one.
  agree?: React.ReactNode;
  failed: Failed | null;
  ready: boolean;
  busy: boolean;
  onStart: () => void;
  // Reads what prevents it again, when that is what the page shows.
  onAgain?: () => void;
  // What the button of a removal says, in the color of an error.
  danger?: string;
  // What the button says, when it is not "Start".
  action?: string;
  // The vendor whose access may have to go up.
  vendor?: Vendor;
  // Where "Cancel" leads, and what the link says when there is no plan.
  back?: string;
  backText?: TextKey;
}) {
  const { t } = useI18n();
  const plan = !note && planned.state === "read" ? planned.plan : null;
  const said =
    note ??
    (planned.state === "asking"
      ? { text: t("overview.reading") }
      : planned.state === "unread"
        ? { text: t("starting.plan.unread"), alert: true }
        : planned.state === "refused"
          ? { text: `${t("starting.failed.invalid")} ${planned.detail}`, alert: true }
          : null);
  return (
    <main className="resource new">
      <div className="new-title">
        <h1>{title}</h1>
      </div>
      <p className="resource-note">{under}</p>
      <section className="new-body" aria-label={title}>
        {about && <p className="new-about">{about}</p>}
        {top}
        {said && (
          <p className={said.alert ? "new-refused" : "resource-note"} role={said.alert ? "alert" : undefined}>
            {said.text}
          </p>
        )}
        {after}
        {plan && (
          <>
            <Before plan={plan} connections={connections} middle={middle} agree={agree} />
            {not && <p className="new-not">{not}</p>}
            {children}
          </>
        )}
        {failed && (
          <p className="new-refused" role="alert">
            <WhyNot failed={failed} vendor={vendor} />
          </p>
        )}
        <div className="automation-actions">
          {plan && (
            <button type="button" className={`automation-button${danger ? " automation-danger" : ""}`} disabled={!ready || busy} onClick={onStart}>
              {danger ?? action ?? t("automation.start")}
            </button>
          )}
          {onAgain && (
            <button type="button" className="automation-button automation-tonal" onClick={onAgain}>
              {t("frame.again")}
            </button>
          )}
          <a className="automation-button automation-tonal" href={back}>
            {t(plan ? "automation.cancel" : backText)}
          </a>
        </div>
      </section>
    </main>
  );
}

// Creating the platform: one row per thing, where it goes and what it costs.
export function CreatePlatform({
  connections,
  search = "",
  turn = 0,
  suffix,
  leave = (to: string) => window.location.assign(to),
}: {
  connections: Connection[] | null;
  search?: string;
  turn?: number;
  suffix?: string;
  leave?: (to: string) => void;
}) {
  const { t } = useI18n();
  const ready = useRead<ReadyAnswer>(PLATFORM_READY_API, turn);
  const { start, busy, failed, before } = useStart({ storage: CREATE_KEY, back: PLATFORM_CREATE_PATH, vendor: "gcp", search, leave });
  const [end] = useState(() => suffix ?? drawn());
  const [alert, setAlert] = useState("80");
  const [seen, setSeen] = useState(false);
  const amount = /^\d{1,6}$/.test(alert.trim()) ? Number(alert.trim()) : 0;
  const sent = before ?? (amount > 0 ? JSON.stringify({ kind: "shared platform", input: { suffix: end, alert: amount } }) : "");
  const planned = usePlan(sent);

  const answer = ready.state === "read" ? ready.answer : null;
  let note: { text: string; alert?: boolean } | null = null;
  if (ready.state === "reading") note = { text: t("overview.reading") };
  else if (ready.state !== "read")
    note = { text: t(`overview.unread.${ready.state as "failed" | Stopped}` as TextKey, { vendor: t("connections.vendor.gcp") }), alert: true };
  else if (answer?.exists) note = { text: t("platform.create.exists") };
  else if (!sent) note = { text: t("platform.create.alert.invalid"), alert: true };
  const noRole = answer?.share === "no";

  return (
    <Screen
      title={t("platform.create")}
      under={t("platform.create.where")}
      about={t("platform.create.about")}
      note={note}
      planned={planned}
      connections={connections}
      not={t("platform.create.not")}
      top={
        <>
          {noRole && (
            <p className="new-refused" role="alert">
              <strong>{t("platform.create.role")}</strong> {t("platform.create.role.about")}{" "}
              <a href={ROLE_HELP} target="_blank" rel="noreferrer">
                {t("platform.create.role.how")}
              </a>
            </p>
          )}
          {!before && answer && !answer.exists && (
            <Field label={t("platform.create.alert")} note={<span className="new-note">{t("platform.create.alert.note")}</span>}>
              <input type="text" inputMode="numeric" value={alert} onChange={(e) => setAlert(e.target.value)} />
            </Field>
          )}
        </>
      }
      failed={failed}
      ready={seen && !noRole}
      busy={busy}
      onStart={() => start(sent)}
    >
      <div className="new-switches">
        <Switch name={t("platform.create.seen")} about={t("platform.create.seen.about")} on={seen} onChange={setSeen} />
      </div>
    </Screen>
  );
}

// Turning the instance on: what an hour costs and until when it stays on.
export function TurnOn({
  connections,
  search = "",
  turn = 0,
  now,
  leave = (to: string) => window.location.assign(to),
}: {
  connections: Connection[] | null;
  search?: string;
  turn?: number;
  now?: Date;
  leave?: (to: string) => void;
}) {
  const { t, language } = useI18n();
  const cloud = useRead<CloudAnswer>(CLOUD_API, turn);
  const { start, busy, failed, before } = useStart({ storage: TURN_KEY, back: PLATFORM_TURN_ON_PATH, vendor: "gcp", search, leave });
  const [seen, setSeen] = useState(false);

  const found = cloud.state === "read" ? (cloud.answer.projects ?? []).find((p) => p.name === PLATFORM)?.environments?.[0] : undefined;
  const managed = [...(found?.shared ?? []), ...(found?.components ?? []).flatMap((c) => c.resources ?? [])];
  const instance = managed.find((r) => r.kind === "database instance");
  const shutdown = shutdownOf(managed);
  const at = shutdown ? daily(word(shutdown.fields?.when)) : null;
  const zone = word(shutdown?.fields?.timeZone);
  // Worked out once: the plan is the same each time it is asked again.
  const hours = useMemo(() => (at ? hoursUntil(at, zone, now ?? new Date()) : 0), [at?.hour, at?.minute, zone]);
  const sent = before ?? (instance ? JSON.stringify({ kind: "shared instance", input: { on: true, hours } }) : "");
  const planned = usePlan(sent);

  let note: { text: string; alert?: boolean } | null = null;
  if (before) note = null;
  else if (cloud.state === "reading") note = { text: t("overview.reading") };
  else if (cloud.state !== "read")
    note = { text: t(`overview.unread.${cloud.state as "failed" | Stopped}` as TextKey, { vendor: t("connections.vendor.gcp") }), alert: true };
  else if (!instance) note = { text: t("platform.turnOn.none"), alert: true };

  const until = at ? t("platform.turnOn.until", { time: clock(language, at), zone }) : t("platform.turnOn.until.never");
  return (
    <Screen
      title={t("platform.turnOn.title")}
      under={instance ? [instance.name, t("connections.vendor.gcp"), instance.region].filter(Boolean).join(" · ") : t("connections.vendor.gcp")}
      about={t("platform.turnOn.about")}
      note={note}
      planned={planned}
      connections={connections}
      not={until}
      failed={failed}
      ready={seen}
      busy={busy}
      onStart={() => start(sent)}
    >
      <div className="new-switches">
        <Switch name={t("platform.turnOn.seen")} about={t("platform.turnOn.seen.about")} on={seen} onChange={setSeen} />
      </div>
    </Screen>
  );
}

// Creating the nightly copy: free, so "Start" works as soon as the plan
// is read.
export function CreateCopy({
  connections,
  search = "",
  leave = (to: string) => window.location.assign(to),
}: {
  connections: Connection[] | null;
  search?: string;
  leave?: (to: string) => void;
}) {
  const { t } = useI18n();
  const { start, busy, failed, before } = useStart({ storage: COPY_KEY, back: PLATFORM_COPY_PATH, vendor: "gcp", search, leave });
  const sent = before ?? JSON.stringify({ kind: "nightly copy", input: {} });
  const planned = usePlan(sent);
  return (
    <Screen
      title={t("platform.copy.create")}
      under={t("platform.create.where")}
      about={t("platform.copy.about")}
      note={null}
      planned={planned}
      connections={connections}
      not={t("platform.copy.not")}
      failed={failed}
      ready
      busy={busy}
      onStart={() => start(sent)}
    />
  );
}
