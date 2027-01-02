import { useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { type Connection } from "./Connections";
import { Field, Row, Switch } from "./NewProject";
import { CLOUD_API, word, type CloudAnswer } from "./Overview";
import { PLATFORM, PLATFORM_START_PATH, Screen, clock, startOf } from "./PlatformTasks";
import { useRead, type Resource, type Stopped } from "./readings";
import { usePlan, useStart } from "./starting";

// The automatic start of the shared instance (docs/layout.md, "Shared
// platform"): one switch, the days and the time, and the cost of a month
// now and after.
const KEY = "aleogr.platform.start";
// The week is shown from Monday on; 0 is Sunday, as in a schedule.
const WEEK = [1, 2, 3, 4, 5, 6, 0];
const SCHEDULES = "Cloud Scheduler jobs";

export type Weekly = { days: number[]; time: string };

// The days and the time of a schedule as the console writes it; null: it is
// not one of those.
export function weekly(when: string): Weekly | null {
  const found = /^(\d{1,2}) (\d{1,2}) \* \* (\*|[0-6](?:,[0-6])*)$/.exec(when.trim());
  if (!found || Number(found[1]) > 59 || Number(found[2]) > 23) return null;
  const days = found[3] === "*" ? [0, 1, 2, 3, 4, 5, 6] : found[3].split(",").map(Number);
  return { days, time: `${found[2].padStart(2, "0")}:${found[1].padStart(2, "0")}` };
}

// The short name of a day of the week, in the language of the screen.
const dayName = (language: string, day: number) =>
  // January 2, 2000 was a Sunday.
  new Intl.DateTimeFormat(language, { weekday: "short", timeZone: "UTC" }).format(new Date(Date.UTC(2000, 0, 2 + day)));

// When the instance turns on by itself, in words. A schedule the console
// does not write is shown as the vendor says it.
export function startWords(t: ReturnType<typeof useI18n>["t"], language: string, when: string): string {
  const it = weekly(when);
  if (!it) return when;
  const [hour, minute] = it.time.split(":").map(Number);
  const time = clock(language, { hour, minute });
  if (it.days.length === WEEK.length) return t("platform.shutdown.daily", { time });
  const days = WEEK.filter((d) => it.days.includes(d)).map((d) => dayName(language, d));
  return t("platform.start.on", { days: days.join(", "), time });
}

// How many schedules there are in every box the console sees, its own or
// not, since the vendor counts them together; null: a box was not read.
export function schedulesIn(answer: CloudAnswer): number | null {
  const environments = (answer.projects ?? []).flatMap((p) => p.environments ?? []);
  const loose = [...(answer.notManaged ?? []), ...(answer.mislabelled ?? [])];
  const unread = [...environments, ...loose].flatMap((b) => b.notRead ?? []).some((n) => n.what === SCHEDULES && n.kind !== "turned off");
  if (unread) return null;
  const all = [
    ...environments.flatMap((e) => [
      ...(e.shared ?? []),
      ...(e.components ?? []).flatMap((c) => c.resources ?? []),
      ...(e.tenants ?? []).flatMap((c) => c.resources ?? []),
      ...(e.notManaged ?? []),
    ]),
    ...loose.flatMap((b) => (b.resources ?? []) as Resource[]),
  ];
  return all.filter((r) => r.kind === "scheduled job").length;
}

export function AutomaticStart({
  connections,
  search = "",
  turn = 0,
  leave = (to: string) => window.location.assign(to),
}: {
  connections: Connection[] | null;
  search?: string;
  turn?: number;
  leave?: (to: string) => void;
}) {
  const { t, language } = useI18n();
  const cloud = useRead<CloudAnswer>(CLOUD_API, turn);
  const { start, busy, failed, before } = useStart({ storage: KEY, back: PLATFORM_START_PATH, vendor: "gcp", search, leave });
  // What was chosen here; null: nothing yet, and what is there is shown.
  const [chosen, setChosen] = useState<(Weekly & { on: boolean }) | null>(null);
  const [seen, setSeen] = useState(false);

  const answer = cloud.state === "read" ? cloud.answer : null;
  const found = (answer?.projects ?? []).find((p) => p.name === PLATFORM)?.environments?.[0];
  const managed = [...(found?.shared ?? []), ...(found?.components ?? []).flatMap((c) => c.resources ?? [])];
  const instance = managed.find((r) => r.kind === "database instance");
  const there = startOf(managed);
  const has = word(there?.fields?.when);
  const now = weekly(has);

  const at = chosen ?? { on: has !== "", ...(now ?? { days: [1, 2, 3, 4, 5], time: "08:00" }) };
  const change = (part: Partial<typeof at>) => {
    setChosen({ ...at, ...part });
    // Another choice is another cost: it has to be seen again.
    setSeen(false);
  };
  const days = [...at.days].sort((a, b) => a - b);
  const same = at.on ? now !== null && now.time === at.time && [...now.days].sort((a, b) => a - b).join() === days.join() : has === "";
  const wrong: TextKey | null = !at.on ? null : days.length === 0 ? "platform.start.noDay" : at.time === "" ? "platform.start.noTime" : null;
  const all = answer ? schedulesIn(answer) : null;
  const input = {
    on: at.on,
    days: at.on ? days : [],
    time: at.on ? at.time : "",
    has,
    ...(all === null ? {} : { schedules: all - (there ? 1 : 0) }),
  };
  const sent = before ?? (instance && !same && !wrong && (chosen || now) ? JSON.stringify({ kind: "automatic start", input }) : "");
  const planned = usePlan(sent);

  let note: { text: string; alert?: boolean } | null = null;
  if (before) note = null;
  else if (cloud.state === "reading") note = { text: t("overview.reading") };
  else if (cloud.state !== "read")
    note = { text: t(`overview.unread.${cloud.state as "failed" | Stopped}` as TextKey, { vendor: t("connections.vendor.gcp") }), alert: true };
  else if (!instance) note = { text: t("platform.turnOn.none"), alert: true };
  else if (wrong) note = { text: t(wrong), alert: true };
  else if (at.on && has && !now && !chosen) note = { text: t("platform.start.other", { when: has }) };
  else if (same) note = { text: t("platform.start.same") };

  return (
    <Screen
      title={t("platform.start")}
      under={[t("place.platform"), instance?.name].filter(Boolean).join(" · ")}
      about={t("platform.start.about")}
      note={note}
      planned={planned}
      connections={connections}
      not={null}
      top={
        !before &&
        instance && (
          <div className="new-card new-card-open platform-start">
            <div className="new-card-body new-card-only">
              <Switch name={t("platform.start.itself")} about={t("platform.start.itself.about")} on={at.on} onChange={(on) => change({ on })} />
              {at.on && (
                <>
                  <Row label={t("platform.start.days")}>
                    <div className="new-options" role="group" aria-label={t("platform.start.days")}>
                      {WEEK.map((d) => (
                        <button
                          key={d}
                          type="button"
                          aria-pressed={at.days.includes(d)}
                          onClick={() => change({ days: at.days.includes(d) ? at.days.filter((x) => x !== d) : [...at.days, d] })}
                        >
                          {dayName(language, d)}
                        </button>
                      ))}
                    </div>
                  </Row>
                  <Field label={t("platform.start.time")} note={<span className="new-note">{t("platform.start.time.zone")}</span>}>
                    <input type="time" value={at.time} onChange={(e) => change({ time: e.target.value })} />
                  </Field>
                </>
              )}
            </div>
          </div>
        )
      }
      middle={
        at.on &&
        !before && (
          <div className="new-switches">
            <Switch name={t("platform.start.seen")} about={t("platform.start.seen.about")} on={seen} onChange={setSeen} />
          </div>
        )
      }
      failed={failed}
      ready={before !== null || !at.on || seen}
      busy={busy}
      onStart={() => start(sent)}
    />
  );
}
